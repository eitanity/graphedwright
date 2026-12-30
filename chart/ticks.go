package chart

import "math"

// The bounds of what a host sets of an axis's ticks, and the least
// distance between two minor ticks, under which none are drawn.
const (
	maxTicks  = 64 // the ticks of a linear scale, or a host's list or step
	maxMinor  = 10 // the parts of a step
	minorGap  = 2
	minorSize = 3 // how far a minor tick reaches from the axis
)

// checkTicks refuses an axis whose Step, Ticks or Minor cannot be used.
func checkTicks(what string, a *Axis) error {
	switch {
	case !(a.Step >= 0 && a.Step <= MaxValue):
		return refuse(what, -1, "its Step is not above 0 and within 1e30")
	case a.Step > 0 && a.Scale != Linear:
		return refuse(what, -1, "a Step on a scale that is not linear")
	case a.Step > 0 && len(a.Ticks) > 0:
		return refuse(what, -1, "both a Step and Ticks")
	case len(a.Ticks) > maxTicks:
		return capErr("ticks on the "+what, len(a.Ticks), maxTicks)
	case a.Minor < 0 || a.Minor > maxMinor:
		return refuse(what, -1, "its Minor is not from 0 to 10")
	case a.Minor > 1 && a.Scale == Linear && len(a.Ticks) > 0:
		return refuse(what, -1, "Minor parts of a step, which a list of Ticks has none of")
	}
	for i, v := range a.Ticks {
		if checkValue(what, -1, v) != nil {
			return refuse(what+" tick", i, "not a finite value within 1e30")
		}
		if i > 0 && v <= a.Ticks[i-1] {
			return refuse(what+" tick", i, "not above the one before")
		}
	}
	return nil
}

// linearAxis is the linear scale of axis a over lo to hi, kept to them
// when fixed: with the ticks or the step the host set, or else with
// steps its format tells apart.
func (r *Renderer) linearAxis(what string, a *Axis, lo, hi float64, fixed bool) (scale, error) {
	lo, hi = widen(lo, hi)
	switch {
	case len(a.Ticks) > 0:
		return linearScale(lo, hi, true), nil
	case a.Step > 0:
		s, ok := stepScale(lo, hi, a.Step, fixed)
		if !ok {
			return s, refuse(what, -1, "its Step makes more than 64 ticks")
		}
		return s, nil
	}
	return r.readable(linearScale(lo, hi, fixed), a.Format, lo, hi, fixed), nil
}

// stepScale is a linear scale over lo to hi of the step given, out to
// the ticks either side unless fixed, and whether its ticks are within
// maxTicks.
func stepScale(lo, hi, step float64, fixed bool) (scale, bool) {
	if !((hi-lo)/step <= maxTicks) {
		return scale{}, false
	}
	if !fixed {
		lo, hi = float64(math.Floor(lo/step+tickTol)*step), float64(math.Ceil(hi/step-tickTol)*step)
	}
	s := scale{lo: lo, hi: hi, step: step, first: float64(math.Ceil(lo/step-tickTol) * step)}
	return s, math.Floor((hi-s.first)/step+tickTol) < maxTicks
}

// readable is linear scale s over lo to hi, with a larger step where two
// of its ticks read the same in format f: the least that tells them
// apart and leaves two or more within lo to hi. When there is none it is
// s, whose ticks are then written to more digits (tickFormat).
func (r *Renderer) readable(s scale, f Format, lo, hi float64, fixed bool) scale {
	if r.distinct(&s, f) {
		return s
	}
	step := s.step
	// bound: 1, 2 and 5 times the table's 61 powers
	for range 3 * decades {
		step = niceStep(float64(step * 1.5))
		if math.Floor(hi/step+tickTol)-math.Ceil(lo/step-tickTol) < 1 {
			return s
		}
		if c := linearSteps(lo, hi, step, fixed); r.distinct(&c, f) {
			return c
		}
	}
	return s
}

// setTicks gives the scale the ticks listed, those inside its range.
func (s *scale) setTicks(list []float64) {
	s.spacing, s.list, s.first, s.n = listTicks, list, 0, 0
	for i, v := range list {
		if !s.holds(v) {
			continue
		}
		if s.n == 0 {
			s.first = float64(i)
		}
		s.n++
	}
}

// holds reports whether v lies in the scale's range, but for rounding.
func (s *scale) holds(v float64) bool {
	if s.kind == Log && v <= 0 {
		return false
	}
	t, tol := s.place(v), float64((s.hi-s.lo)*tickTol)
	return t >= s.lo-tol && t <= s.hi+tol
}

// minors is how many places minor tries for a minor tick on a scale of
// Minor parts: none when they would stand closer than minorGap.
func (s *scale) minors(parts int) int {
	if parts < 2 {
		return 0
	}
	gap, n := 0.0, 0
	switch s.kind {
	case Linear:
		gap, n = s.step/float64(parts), (s.ticks()+1)*parts
	case Log:
		gap, n = 1-log10(9), 8*decades
	case SymLog:
		// The closest are the two up to the first power past the
		// threshold.
		p := pow10(s.power - 1)
		gap, n = s.place(float64(10*p))-s.place(float64(9*p)), 2*8*decades
	}
	if !(float64(gap*abs(s.b-s.a)) >= float64(minorGap*(s.hi-s.lo))) {
		return 0
	}
	return n
}

// minor is the value at place j for a minor tick, and whether there is
// one: inside the range and at none of the ticks. On a linear scale it
// is a part of a step, from the step before the first tick; on a log
// scale 2 to 9 times each power of ten, and on a symmetric log scale the
// same past the threshold, those above 0 and then those below.
func (s *scale) minor(j, parts int) (float64, bool) {
	var v float64
	switch s.kind {
	case Linear:
		if j%parts == 0 {
			return 0, false
		}
		v = s.first + float64((float64(j)/float64(parts)-1)*s.step)
		return v, s.holds(v)
	case Log:
		v = timesPower(j)
	case SymLog:
		v = timesPower(j % (8 * decades))
		if v <= float64(s.threshold*(1+tickTol)) {
			return 0, false
		}
		if j >= 8*decades {
			v = -v
		}
	}
	return v, s.holds(v) && !s.ticked(v)
}

// timesPower is the j-th of 2 to 9 times each power of ten in order.
func timesPower(j int) float64 {
	return float64(float64(2+j%8) * decade(j/8))
}

// ticked reports whether the scale has a tick at v, but for rounding.
func (s *scale) ticked(v float64) bool {
	t, tol := s.place(v), float64((s.hi-s.lo)*tickTol)
	for k := range s.ticks() {
		if abs(s.place(s.tick(k))-t) <= tol {
			return true
		}
	}
	return false
}

// minorTicks writes the minor ticks of both axes: short marks out from
// the axis, with no label and no grid line.
func (r *Renderer) minorTicks(xa, ya *Axis, f *plotFrame) {
	for j := range f.x.minors(xa.Minor) {
		if v, ok := f.x.minor(j, xa.Minor); ok {
			x := f.x.at(v)
			r.line("minor x", x, f.bottom, x, f.bottom+minorSize)
		}
	}
	for j := range f.y.minors(ya.Minor) {
		if v, ok := f.y.minor(j, ya.Minor); ok {
			y := f.y.at(v)
			r.line("minor y", f.x.a-minorSize, y, f.x.a, y)
		}
	}
}
