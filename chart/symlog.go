package chart

// A symmetric log scale draws a value x at
//
//	sign(x) · log10(1 + |x|/threshold)
//
// so that 0 is at 0, values within the threshold of it are spaced nearly
// as on a linear scale, and values well past it, of either sign, as on a
// log scale, with no break between.

// symlog is where a symmetric log scale of the threshold given draws v.
// The threshold is MinLog or more and v within MaxValue, so the ratio
// is finite.
func symlog(v, threshold float64) float64 {
	l := log10(1 + abs(v)/threshold)
	if v < 0 {
		return -l
	}
	return l
}

// checkThreshold refuses a symmetric log axis whose Threshold is not
// above 0, within the values a log scale takes.
func checkThreshold(what string, a *Axis) error {
	if a.Scale == SymLog && !(a.Threshold >= MinLog && a.Threshold <= MaxValue) {
		return refuse(what, -1, "a symmetric log scale takes a Threshold above 0, from 1e-30 to 1e30")
	}
	return nil
}

// symLogScale is a symmetric log scale from lo to hi, ending at them; a
// single value, or a range too narrow to draw, takes the part of the
// scale that holds it (symLogPart).
func symLogScale(lo, hi, threshold float64) scale {
	s := scale{kind: SymLog, threshold: threshold, lo: symlog(lo, threshold), hi: symlog(hi, threshold)}
	if !(s.hi-s.lo >= tickTol) {
		lo, hi = symLogPart(lo, threshold)
		s.lo, s.hi = symlog(lo, threshold), symlog(hi, threshold)
	}
	s.symLogTicks(lo, hi)
	return s
}

// symLogPart is the part of a symmetric log scale that holds v: from 0
// to the threshold, or past it the decade, on v's side of 0.
func symLogPart(v, threshold float64) (lo, hi float64) {
	a := abs(v)
	hi = threshold
	if a > threshold {
		e := min(exponent(a), minDecade+decades-2)
		lo, hi = pow10(e), pow10(e+1)
	}
	if v < 0 {
		return -hi, -lo
	}
	return lo, hi
}

// symLogTicks finds the ticks of a symmetric log scale from lo to hi,
// inside it: 0, the threshold either side of it and the powers of ten
// past that, when there are 2 or more; else a linear scale's steps.
func (s *scale) symLogTicks(lo, hi float64) {
	e := exponent(s.threshold)
	// bound: the table's powers, 61
	for e < minDecade+decades && pow10(e) <= float64(s.threshold*(1+tickTol)) {
		e++
	}
	s.power = e
	tlo, thi := lo-float64(abs(lo)*tickTol), hi+float64(abs(hi)*tickTol)
	// The powers from e to the table's last, after 0 and the threshold.
	last := 1 + minDecade + decades - e
	n, first := 0, 0
	// bound: the ticks either side of 0, 61 or fewer each
	for j := -last; j <= last; j++ {
		if v := s.symLogTick(j); v >= tlo && v <= thi {
			if n == 0 {
				first = j
			}
			n++
		}
	}
	if n >= 2 {
		s.spacing, s.first, s.n = symPowers, float64(first), n
		return
	}
	s.stepsWithin(lo, hi)
}

// symLogTick is the j-th tick of a symmetric log scale from 0, below it
// for j below 0: the threshold, then the powers of ten past it.
func (s *scale) symLogTick(j int) float64 {
	k := max(j, -j)
	v := 0.0
	switch {
	case k == 1:
		v = s.threshold
	case k > 1:
		v = pow10(s.power + k - 2)
	}
	if j < 0 {
		return -v
	}
	return v
}
