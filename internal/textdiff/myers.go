package textdiff

import "math/bits"

// markChanges aligns a and b and reports, for every element, whether it is
// outside the common subsequence (deleted from a, or inserted into b).
//
// It is Myers' O((N+M)·D) algorithm in linear space (the "middle snake"
// bisection), so similar inputs cost time proportional to their size plus the
// size of the difference, not N·M. Two safeguards keep pathological inputs
// fast without falling back to "everything changed":
//
//   - Elements that never occur on the other side are changes in every
//     alignment, so they are marked first and left out of the search. Two
//     unrelated texts therefore finish in linear time.
//   - When one bisection step has searched more than a cost limit of edit
//     distance, it splits at the furthest point reached instead of insisting
//     on the exact middle. The result is still a valid alignment that keeps
//     long common runs; it may just not be the shortest one (git and GNU diff
//     use the same kind of limit).
func markChanges(a, b []int) (ca, cb []bool) {
	ca = make([]bool, len(a))
	cb = make([]bool, len(b))

	inA := make(map[int]struct{}, len(a))
	for _, v := range a {
		inA[v] = struct{}{}
	}
	inB := make(map[int]struct{}, len(b))
	for _, v := range b {
		inB[v] = struct{}{}
	}
	var xa, xb, ia, ib []int
	for i, v := range a {
		if _, ok := inB[v]; ok {
			xa = append(xa, v)
			ia = append(ia, i)
		} else {
			ca[i] = true
		}
	}
	for j, v := range b {
		if _, ok := inA[v]; ok {
			xb = append(xb, v)
			ib = append(ib, j)
		} else {
			cb[j] = true
		}
	}

	m := &myers{a: xa, b: xb, ca: make([]bool, len(xa)), cb: make([]bool, len(xb))}
	m.limit = costLimit(len(xa) + len(xb))
	m.compare(0, len(xa), 0, len(xb))
	for k, c := range m.ca {
		if c {
			ca[ia[k]] = true
		}
	}
	for k, c := range m.cb {
		if c {
			cb[ib[k]] = true
		}
	}
	return ca, cb
}

// costLimit is how far (in edit distance) one bisection searches before
// settling for an approximate split: about √(N+M), never below 256.
func costLimit(total int) int {
	l := 1 << ((bits.Len(uint(total)) + 1) / 2)
	return max(l, 256)
}

type myers struct {
	a, b   []int
	ca, cb []bool
	limit  int
	v1, v2 []int
}

func (m *myers) compare(x0, x1, y0, y1 int) {
	for {
		for x0 < x1 && y0 < y1 && m.a[x0] == m.b[y0] {
			x0++
			y0++
		}
		for x1 > x0 && y1 > y0 && m.a[x1-1] == m.b[y1-1] {
			x1--
			y1--
		}
		switch {
		case x0 == x1:
			for j := y0; j < y1; j++ {
				m.cb[j] = true
			}
			return
		case y0 == y1:
			for i := x0; i < x1; i++ {
				m.ca[i] = true
			}
			return
		}
		x, y, ok := m.split(x0, x1, y0, y1)
		if !ok {
			for i := x0; i < x1; i++ {
				m.ca[i] = true
			}
			for j := y0; j < y1; j++ {
				m.cb[j] = true
			}
			return
		}
		// Recurse on the head, loop on the tail: the heuristic split makes
		// the head the short side, so the stack stays shallow.
		m.compare(x0, x, y0, y)
		x0, y0 = x, y
	}
}

// split finds a point (x, y) on an alignment path of a[x0:x1] / b[y0:y1]
// that is strictly inside the box, so both halves can be aligned
// separately. Both ranges are non-empty and their first and last elements
// differ (compare trims common ends first).
func (m *myers) split(x0, x1, y0, y1 int) (int, int, bool) {
	n, mm := x1-x0, y1-y0
	maxD := (n + mm + 1) / 2
	off := maxD
	size := 2*maxD + 2
	if cap(m.v1) < size {
		m.v1 = make([]int, size)
		m.v2 = make([]int, size)
	}
	v1, v2 := m.v1[:size], m.v2[:size]
	for i := range v1 {
		v1[i] = -1
		v2[i] = -1
	}
	v1[off+1] = 0
	v2[off+1] = 0
	delta := n - mm
	front := delta%2 != 0
	k1start, k1end, k2start, k2end := 0, 0, 0, 0
	a, b := m.a, m.b

	inside := func(x, y int) bool {
		return (x > 0 || y > 0) && (x < n || y < mm) && x >= 0 && y >= 0 && x <= n && y <= mm
	}

	for d := 0; d < maxD; d++ {
		if d > m.limit {
			// Too expensive to find the exact middle: split where the
			// forward search got furthest.
			bx, by := -1, -1
			for k := -d + k1start + 1; k <= d-k1end-1; k += 2 {
				x := v1[off+k]
				if x < 0 {
					continue
				}
				y := x - k
				if x <= n && y <= mm && x+y > bx+by && inside(x, y) {
					bx, by = x, y
				}
			}
			if bx >= 0 {
				return x0 + bx, y0 + by, true
			}
			return x0 + n/2, y0 + mm/2, n >= 2 || mm >= 2
		}
		for k1 := -d + k1start; k1 <= d-k1end; k1 += 2 {
			o := off + k1
			var x int
			if k1 == -d || (k1 != d && v1[o-1] < v1[o+1]) {
				x = v1[o+1]
			} else {
				x = v1[o-1] + 1
			}
			y := x - k1
			for x < n && y < mm && a[x0+x] == b[y0+y] {
				x++
				y++
			}
			v1[o] = x
			switch {
			case x > n:
				k1end += 2
			case y > mm:
				k1start += 2
			case front:
				o2 := off + delta - k1
				if o2 >= 0 && o2 < size && v2[o2] != -1 && x >= n-v2[o2] && inside(x, y) {
					return x0 + x, y0 + y, true
				}
			}
		}
		for k2 := -d + k2start; k2 <= d-k2end; k2 += 2 {
			o := off + k2
			var x int
			if k2 == -d || (k2 != d && v2[o-1] < v2[o+1]) {
				x = v2[o+1]
			} else {
				x = v2[o-1] + 1
			}
			y := x - k2
			for x < n && y < mm && a[x0+n-x-1] == b[y0+mm-y-1] {
				x++
				y++
			}
			v2[o] = x
			switch {
			case x > n:
				k2end += 2
			case y > mm:
				k2start += 2
			case !front:
				o1 := off + delta - k2
				if o1 >= 0 && o1 < size && v1[o1] != -1 {
					fx := v1[o1]
					fy := off + fx - o1
					if fx >= n-x && inside(fx, fy) {
						return x0 + fx, y0 + fy, true
					}
				}
			}
		}
	}
	return 0, 0, false
}
