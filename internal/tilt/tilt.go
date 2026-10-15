// Package tilt tells how the CoreS3 is held from its accelerometer: upright,
// lying flat, or rolled to the left or right.
//
// An accelerometer at rest reads the reaction to gravity, so the axis that
// points up reads +1 g. Only the direction of that vector matters here, so
// readings are used in raw sensor counts.
package tilt

import (
	"math"
	"time"
)

// Pose is how the device is held.
type Pose uint8

const (
	Upright Pose = iota // screen vertical and level
	Flat                // lying on its back or face
	Left                // screen vertical, left edge lowered
	Right               // screen vertical, right edge lowered
)

// RightSign is +1 when the accelerometer X axis points to the right edge
// of the screen, and -1 when it points to the left edge. On the
// CoreS3-Lite, X points right and Y points to the top of the screen.
const RightSign = 1

// Thresholds on the share of gravity along an axis. Entering a pose needs
// a larger angle than leaving it, so that a device held near a boundary
// does not switch back and forth.
const (
	flatEnter = 0.82 // cos 35°: the screen is within 35° of horizontal
	flatExit  = 0.71 // cos 45°
	tiltEnter = 0.34 // sin 20°: the screen is rolled by more than 20°
	tiltExit  = 0.21 // sin 12°
)

// SettleTime is how long a new pose must hold before it is reported. It
// keeps Monchi from reacting while the device is being picked up.
const SettleTime = 200 * time.Millisecond

// Accel is one accelerometer reading.
type Accel struct{ X, Y, Z int16 }

// Classify returns the pose for a. current is the pose reported so far and
// decides which thresholds apply.
func Classify(a Accel, current Pose) Pose {
	// The squares of int16 readings can overflow int32.
	x, y, z := float32(a.X), float32(a.Y), float32(a.Z)
	length := float32(math.Sqrt(float64(x*x + y*y + z*z)))
	if length == 0 {
		return current
	}
	flatShare := abs(z) / length
	if flatShare > flatEnter || (current == Flat && flatShare > flatExit) {
		return Flat
	}
	// Lowering the right edge turns the X axis toward the ground, where the
	// reading becomes negative.
	rightShare := -x * RightSign / length
	switch {
	case rightShare > tiltEnter || (current == Right && rightShare > tiltExit):
		return Right
	case -rightShare > tiltEnter || (current == Left && -rightShare > tiltExit):
		return Left
	}
	return Upright
}

func abs(v float32) float32 { return max(v, -v) }

// Detector reports a pose once it has held for SettleTime. The zero value
// starts Upright.
type Detector struct {
	pose         Pose
	pending      Pose
	pendingSince time.Time
}

// Update classifies a reading taken at now and returns the reported pose.
func (d *Detector) Update(a Accel, now time.Time) Pose {
	next := Classify(a, d.pose)
	switch {
	case next == d.pose:
		d.pending = d.pose
	case next != d.pending:
		d.pending, d.pendingSince = next, now
	case now.Sub(d.pendingSince) >= SettleTime:
		d.pose = next
	}
	return d.pose
}

// Pose returns the pose reported by the last Update.
func (d *Detector) Pose() Pose { return d.pose }
