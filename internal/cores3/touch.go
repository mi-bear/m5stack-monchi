//go:build tinygo

package cores3

const (
	ft6336Addr         = 0x38
	ft6336TouchCount   = 0x02
	ft6336TouchCountOK = 0x0F // lower nibble holds the number of points
	ft6336MaxPoints    = 2
)

// Touched reports whether a finger is on the screen. Monchi only needs a
// tap, so coordinates are not read.
func (b *Board) Touched() (bool, error) {
	n, err := b.readReg(ft6336Addr, ft6336TouchCount)
	if err != nil {
		return false, err
	}
	points := n & ft6336TouchCountOK
	return points >= 1 && points <= ft6336MaxPoints, nil
}
