package gdb

import (
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"rv32emu/internal/bus"
	"rv32emu/internal/cpu"
	as "rv32emu/internal/rvasm"
)

const base = 0x80000000

type client struct {
	t    *testing.T
	conn net.Conn
	in   *bufio.Reader
	hart *cpu.Hart
	done chan error
}

func start(t *testing.T, code []byte, fail func() error) *client {
	t.Helper()
	ram := bus.NewMemory(base, 1<<16)
	ram.Program(base, code)
	ram.Protect(base, 4) // a primeira instrução faz papel de ROM
	b := bus.New(ram)
	h := cpu.New(b, base)
	if err := b.Map(bus.ExitBase, bus.ExitSize, bus.NewExit(h.Exit)); err != nil {
		t.Fatal(err)
	}
	here, there := net.Pipe()
	here.SetDeadline(time.Now().Add(10 * time.Second))
	c := &client{t, here, bufio.NewReader(here), h, make(chan error, 1)}
	go func() {
		c.done <- Serve(there, Target{Hart: h, Bus: b, Err: fail})
		there.Close()
	}()
	t.Cleanup(func() { here.Close() })
	return c
}

func (c *client) write(raw string) {
	c.t.Helper()
	if _, err := c.conn.Write([]byte(raw)); err != nil {
		c.t.Fatal(err)
	}
}

func frame(data string) string {
	var sum byte
	for i := 0; i < len(data); i++ {
		sum += data[i]
	}
	return fmt.Sprintf("$%s#%02x", data, sum)
}

func (c *client) read() string {
	c.t.Helper()
	msg, err := next(c.in)
	if err != nil || msg.kind != msgPacket {
		c.t.Fatalf("resposta %+v: %v", msg, err)
	}
	return msg.data
}

func (c *client) ask(data string) string {
	c.t.Helper()
	c.write(frame(data))
	return c.read()
}

func (c *client) want(data, reply string) {
	c.t.Helper()
	if got := c.ask(data); got != reply {
		c.t.Errorf("%q respondeu %q, esperado %q", data, got, reply)
	}
}

// loop: conta em a0, guarda em 0x80000100, lê de volta e repete.
func loop() []byte {
	return as.Bytes(
		as.LUI(as.A1, 0x80000),
		as.ADDI(as.A0, as.A0, 1),
		as.SW(as.A0, as.A1, 0x100),
		as.LW(as.A2, as.A1, 0x100),
		as.BEQ(as.Zero, as.Zero, -12),
	)
}

func TestRegistersAndMemory(t *testing.T) {
	c := start(t, loop(), nil)
	c.want("?", "S05")
	c.want("p20", "00000080")
	c.want("P0a=78563412", "OK")
	c.want("pa", "78563412")
	c.want("P0=01000000", "OK")
	c.want("p0", "00000000")
	if got := c.ask("g"); len(got) != 33*8 || got[10*8:11*8] != "78563412" {
		t.Errorf("g = %q", got)
	}
	c.want("G"+strings.Repeat("04000080", 33), "OK")
	c.want("p1f", "04000080")
	c.want("G00", "E16")
	c.want("p343", "E16") // 65 + 0x302: entre os CSRs, mas inexistente
	c.want("P346=00010080", "OK")
	c.want("p346", "00010080") // 65 + 0x305 (mtvec)
	c.want("Pf55=01000000", "E16")

	c.want("M80000200,4:01020304", "OK")
	c.want("m80000200,4", "01020304")
	c.want("X80000200,2:}\x03}\x04", "OK") // bytes escapados: '#' e '$'
	c.want("m80000200,4", "23240304")
	c.want("M80000000,1:ff", "OK") // o depurador pode gravar em ROM
	c.want("m8000fffe,8", "0000")  // só a parte que existe
	c.want("m10001000,4", "E0e")
	c.want("M10001000,1:01", "E0e")
	c.want("m80000200", "E16")
	c.want("M80000200,4:01", "E16")
}

func TestBreakpointsAndStep(t *testing.T) {
	c := start(t, loop(), nil)
	c.want("s", "S05")
	c.want("p20", "04000080")
	c.want("Z0,80000008,4", "OK")
	c.want("Z1,80000008,4", "OK")
	c.want("c", "T05swbreak:;")
	c.want("pa", "01000000")
	c.want("z0,80000008,4", "OK")
	c.want("vCont;c:1", "T05hwbreak:;")
	c.want("pa", "02000000")
	c.want("z1,80000008,4", "OK")
	c.want("vCont;s:1;c", "S05")
	c.want("p20", "0c000080")
	c.want("Z0,80000002,2", "E16")
	c.want("Z0,10001000,4", "E0e")
	c.want("Z9,80000000,4", "")
}

func TestWatchpoints(t *testing.T) {
	c := start(t, loop(), nil)
	c.want("Z2,80000100,4", "OK")
	c.want("c", "T05watch:80000100;")
	c.want("p20", "0c000080")
	c.want("z2,80000100,4", "OK")
	c.want("Z3,80000102,1", "OK") // um byte dentro da palavra lida
	c.want("c", "T05rwatch:80000102;")
	c.want("p20", "10000080")
	c.want("z3,80000102,1", "OK")
	c.want("Z4,80000100,4", "OK")
	c.want("c", "T05awatch:80000100;")
	c.want("p20", "0c000080")
	c.want("c", "T05awatch:80000100;")
	c.want("p20", "10000080")
	c.want("Z2,80000100,0", "E16")
	c.want("Z2,ffffffff,2", "E16")
}

func TestInterrupt(t *testing.T) {
	c := start(t, loop(), nil)
	c.write(frame("c") + "\x03") // colado ao pacote: não pode se perder
	if got := c.read(); got != "S02" {
		t.Errorf("Ctrl+C respondeu %q", got)
	}
	c.want("?", "S02")
}

func TestHalts(t *testing.T) {
	for _, tc := range []struct {
		name, stop string
		code       []uint32
	}{
		{"ebreak", "S05", []uint32{as.EBREAK}},
		{"ecall", "S0c", []uint32{as.ECALL}},
		{"ilegal", "S04", []uint32{0}},
		{"acesso", "S0b", []uint32{as.LW(as.A0, as.Zero, 0)}},
		{"desalinhado", "S0a", []uint32{as.LW(as.A0, as.Zero, 1)}},
		{"laço", "S05", []uint32{as.BEQ(as.Zero, as.Zero, 0)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := start(t, as.Bytes(append(tc.code, as.ADDI(as.A0, as.Zero, 7), as.EBREAK)...), nil)
			if got := c.ask("c"); !strings.HasPrefix(got, "O") {
				t.Fatalf("esperado o motivo no console, veio %q", got)
			}
			if got := c.read(); got != tc.stop {
				t.Errorf("parada %q, esperado %q", got, tc.stop)
			}
			// Mudar o pc (comando jump do GDB) retoma o programa.
			c.want("P20=04000080", "OK")
			c.want("s", "S05")
			c.want("pa", "07000000")
		})
	}
}

func TestExitEndsSession(t *testing.T) {
	c := start(t, as.Bytes(as.LUI(as.A1, 0x10001), as.ADDI(as.A0, as.Zero, 7), as.SW(as.A0, as.A1, 0)), nil)
	c.want("c", "W03")
	if err := <-c.done; err != nil {
		t.Error(err)
	}
}

func TestFraming(t *testing.T) {
	c := start(t, loop(), nil)
	raw := func(send, want string) {
		t.Helper()
		c.write(send)
		buf := make([]byte, len(want))
		for i := range buf {
			b, err := c.in.ReadByte()
			if err != nil {
				t.Fatal(err)
			}
			buf[i] = b
		}
		if string(buf) != want {
			t.Errorf("%q respondeu %q, esperado %q", send, buf, want)
		}
	}
	raw("$?#00", "-")
	raw("+"+frame("?"), "+"+frame("S05"))
	raw(frame("QStartNoAckMode"), "+"+frame("OK"))
	raw(frame("?"), frame("S05"))
	raw(frame("naoexiste"), frame(""))
	raw(frame("D"), frame("OK"))
	if err := <-c.done; err != nil {
		t.Error(err)
	}
}

func TestEndings(t *testing.T) {
	t.Run("kill", func(t *testing.T) {
		c := start(t, loop(), nil)
		c.write(frame("k"))
		go c.in.ReadByte() // o "+"
		if err := <-c.done; err != nil {
			t.Error(err)
		}
	})
	t.Run("conexão caiu durante o continue", func(t *testing.T) {
		c := start(t, loop(), nil)
		c.write(frame("c"))
		c.conn.Close()
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("o servidor continuou rodando")
		}
	})
	t.Run("falha da UART", func(t *testing.T) {
		boom := errors.New("disco cheio")
		c := start(t, loop(), func() error { return boom })
		c.want("c", "S05")
		if err := <-c.done; err != boom {
			t.Errorf("erro %v", err)
		}
	})
	t.Run("pacote gigante", func(t *testing.T) {
		c := start(t, loop(), nil)
		go c.conn.Write([]byte("$" + strings.Repeat("a", maxPacket+2)))
		if err := <-c.done; err == nil {
			t.Error("deveria recusar")
		}
	})
}

func TestTargetDescription(t *testing.T) {
	c := start(t, loop(), nil)
	var got strings.Builder
	for {
		part := c.ask(fmt.Sprintf("qXfer:features:read:target.xml:%x,100", got.Len()))
		got.WriteString(part[1:])
		if part[0] == 'l' {
			break
		}
	}
	var doc struct {
		Regs []struct {
			Name string `xml:"name,attr"`
			Num  uint32 `xml:"regnum,attr"`
		} `xml:"feature>reg"`
	}
	dec := xml.NewDecoder(strings.NewReader(got.String()))
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Regs) != 33+len(csrs) {
		t.Errorf("%d registradores", len(doc.Regs))
	}
	for _, r := range doc.Regs {
		if got := c.ask(fmt.Sprintf("p%x", r.Num)); len(got) != 8 {
			t.Errorf("%s: %q", r.Name, got)
		}
	}
}
