package hw

// SPIBus is hardware spidev or GPIO bit-bang.
type SPIBus interface {
	Transfer(tx []byte) ([]byte, error)
	Close() error
}
