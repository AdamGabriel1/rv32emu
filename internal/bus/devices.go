package bus

import "io"

// Mapa padrão de MMIO.
const (
	UARTBase, UARTSize         uint32 = 0x10000000, 8
	ExitBase, ExitSize         uint32 = 0x10001000, 8
	CountersBase, CountersSize uint32 = 0x10002000, 16
)

const (
	uartData    = 0
	uartLCR     = 3
	uartLSR     = 5
	lcrDLAB     = 0x80
	lsrRXReady  = 0x01
	lsrTXIdle   = 0x60
	exitDoneBit = 1
)

// UART é um subconjunto síncrono do 16550.
type UART struct {
	tx  io.Writer
	rx  []byte
	lcr uint32
	err error
}

// NewUART transmite para tx e recebe os bytes de rx, em ordem.
func NewUART(tx io.Writer, rx []byte) *UART { return &UART{tx: tx, rx: rx} }

// Err devolve o primeiro erro de escrita em tx, se houve.
func (u *UART) Err() error { return u.err }

func (u *UART) Load(off, _ uint32) (uint32, bool) {
	switch off {
	case uartData:
		if u.lcr&lcrDLAB != 0 || len(u.rx) == 0 {
			return 0, true
		}
		c := u.rx[0]
		u.rx = u.rx[1:]
		return uint32(c), true
	case uartLCR:
		return u.lcr, true
	case uartLSR:
		if len(u.rx) > 0 {
			return lsrTXIdle | lsrRXReady, true
		}
		return lsrTXIdle, true
	}
	return 0, true
}

func (u *UART) Store(off, _, val uint32) bool {
	switch off {
	case uartData:
		// Com DLAB ligado, o offset 0 é o divisor de baud rate, não dados.
		if u.lcr&lcrDLAB == 0 && u.err == nil {
			_, u.err = u.tx.Write([]byte{byte(val)})
		}
	case uartLCR:
		u.lcr = val & 0xff
	}
	return true
}

// Exit é o registrador tohost: escrever (código<<1)|1 encerra a emulação.
type Exit struct{ onExit func(code uint32) }

// NewExit chama onExit quando o programa pede término.
func NewExit(onExit func(code uint32)) *Exit { return &Exit{onExit} }

func (*Exit) Load(_, _ uint32) (uint32, bool) { return 0, true }

func (e *Exit) Store(off, _, val uint32) bool {
	if off != 0 || val == 0 {
		return true
	}
	if val&exitDoneBit == 0 {
		return false
	}
	e.onExit(val >> 1)
	return true
}

// Counters expõe cycle e instret, somente leitura, em palavras de 32 bits.
type Counters struct {
	read func() (cycle, instret uint64)
}

// NewCounters lê os contadores por meio de read.
func NewCounters(read func() (cycle, instret uint64)) *Counters { return &Counters{read} }

func (c *Counters) Load(off, size uint32) (uint32, bool) {
	if size != 4 {
		return 0, false
	}
	cycle, instret := c.read()
	switch off {
	case 0:
		return uint32(cycle), true
	case 4:
		return uint32(cycle >> 32), true
	case 8:
		return uint32(instret), true
	case 12:
		return uint32(instret >> 32), true
	}
	return 0, false
}

func (*Counters) Store(_, _, _ uint32) bool { return false }
