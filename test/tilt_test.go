package test

import (
	"math"
	"testing"
	"time"

	"github.com/mi-bear/m5stack-monchi/internal/tilt"
)

// oneG is 1 g in BMI270 counts at its default range of ±8 g.
const oneG = 4096

// screenUpright returns the reading when the screen stands upright and is
// rolled by deg degrees; positive deg lowers the right edge.
func screenUpright(deg float64) tilt.Accel {
	rad := deg * math.Pi / 180
	return tilt.Accel{
		X: int16(math.Round(-math.Sin(rad) * oneG * float64(tilt.RightSign))),
		Y: int16(math.Round(math.Cos(rad) * oneG)),
	}
}

// screenFacingUp returns the reading when the device lies on its back and
// its top edge is lifted by deg degrees.
func screenFacingUp(deg float64) tilt.Accel {
	rad := deg * math.Pi / 180
	return tilt.Accel{
		Y: int16(math.Round(math.Sin(rad) * oneG)),
		Z: int16(math.Round(math.Cos(rad) * oneG)),
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name    string
		accel   tilt.Accel
		current tilt.Pose
		want    tilt.Pose
	}{
		{"upright", screenUpright(0), tilt.Upright, tilt.Upright},
		{"flat facing up", screenFacingUp(0), tilt.Upright, tilt.Flat},
		{"flat facing down", tilt.Accel{Z: -oneG}, tilt.Upright, tilt.Flat},
		{"right", screenUpright(30), tilt.Upright, tilt.Right},
		{"left", screenUpright(-30), tilt.Upright, tilt.Left},
		{"lying on its side counts as tilted", screenUpright(90), tilt.Upright, tilt.Right},

		// Entering needs the larger angle.
		{"small tilt stays upright", screenUpright(15), tilt.Upright, tilt.Upright},
		{"just past tilt enter", screenUpright(21), tilt.Upright, tilt.Right},
		{"leaning back stays upright", screenFacingUp(50), tilt.Upright, tilt.Upright},
		{"just past flat enter", screenFacingUp(34), tilt.Upright, tilt.Flat},

		// Leaving needs the smaller angle (hysteresis).
		{"walking keeps walking at 15°", screenUpright(15), tilt.Right, tilt.Right},
		{"walking stops below 12°", screenUpright(10), tilt.Right, tilt.Upright},
		{"sleeping keeps sleeping at 40°", screenFacingUp(40), tilt.Flat, tilt.Flat},
		{"sleeping wakes past 45°", screenFacingUp(50), tilt.Flat, tilt.Upright},
		{"tilting the other way switches direction", screenUpright(-30), tilt.Right, tilt.Left},
		{"small tilt the other way does not keep walking", screenUpright(-15), tilt.Right, tilt.Upright},

		{"no reading keeps the pose", tilt.Accel{}, tilt.Flat, tilt.Flat},
		// The squared length exceeds int32 here.
		{"largest readings do not overflow", tilt.Accel{Y: math.MinInt16, Z: math.MinInt16}, tilt.Upright, tilt.Upright},
	}
	for _, c := range cases {
		if got := tilt.Classify(c.accel, c.current); got != c.want {
			t.Errorf("%s: Classify(%+v, %v) = %v, want %v", c.name, c.accel, c.current, got, c.want)
		}
	}
}

func TestDetectorWaitsBeforeChanging(t *testing.T) {
	start := time.Unix(0, 0)
	var d tilt.Detector
	if got := d.Update(screenFacingUp(0), start); got != tilt.Upright {
		t.Fatalf("first reading: %v, want Upright until it settles", got)
	}
	if got := d.Update(screenFacingUp(0), start.Add(tilt.SettleTime-time.Millisecond)); got != tilt.Upright {
		t.Fatalf("before SettleTime: %v, want Upright", got)
	}
	if got := d.Update(screenFacingUp(0), start.Add(tilt.SettleTime)); got != tilt.Flat {
		t.Fatalf("after SettleTime: %v, want Flat", got)
	}
	if d.Pose() != tilt.Flat {
		t.Fatalf("Pose() = %v, want Flat", d.Pose())
	}
}

func TestDetectorRestartsWaitWhenPoseFlickers(t *testing.T) {
	start := time.Unix(0, 0)
	var d tilt.Detector
	d.Update(screenUpright(30), start)
	d.Update(screenUpright(0), start.Add(tilt.SettleTime/2)) // back to upright for a moment
	d.Update(screenUpright(30), start.Add(tilt.SettleTime*3/4))
	if got := d.Update(screenUpright(30), start.Add(tilt.SettleTime)); got != tilt.Upright {
		t.Fatalf("got %v, want Upright: the wait must restart after the flicker", got)
	}
	if got := d.Update(screenUpright(30), start.Add(tilt.SettleTime*7/4)); got != tilt.Right {
		t.Fatalf("got %v, want Right", got)
	}
}

func TestDetectorRestartsWaitWhenTargetChanges(t *testing.T) {
	start := time.Unix(0, 0)
	var d tilt.Detector
	d.Update(screenUpright(30), start)
	d.Update(screenUpright(-30), start.Add(tilt.SettleTime/2))
	if got := d.Update(screenUpright(-30), start.Add(tilt.SettleTime)); got != tilt.Upright {
		t.Fatalf("got %v, want Upright: Left has not been held for SettleTime", got)
	}
	if got := d.Update(screenUpright(-30), start.Add(tilt.SettleTime*3/2)); got != tilt.Left {
		t.Fatalf("got %v, want Left", got)
	}
}
