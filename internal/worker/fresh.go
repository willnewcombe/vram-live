package worker

func (s *test) freshProbe() (testedMiB int, badWords int64) {
	return s.sampleFresh(256 * mib / size)
}

// The one-off recheck covers more fresh allocations after a held anomaly.
func (s *test) recheckFresh() (testedMiB int, badWords int64) {
	return s.sampleFresh(1024 * mib / size)
}

// sampleFresh tests temporary allocations. A zero size always means skipped,
// never a clean pass. Fresh allocations may reuse the same physical pages.
// Call on the CUDA thread, serially with the other tests sharing s.stats.
func (s *test) sampleFresh(count int) (testedMiB int, badWords int64) {
	const reserve = 4096 * mib
	batch := make([]*block, 0, count)
	for i := 0; i < count; i++ {
		if i%16 == 0 {
			s.check()
		}
		// Budget the entire remaining batch. Other applications can allocate
		// between queries, so recheck after getting the final buffer too.
		free, _ := s.mem()
		if free < reserve+uint64((count-i)*size) {
			return 0, 0
		}
		p := s.allocate()
		if p == 0 {
			return 0, 0
		}
		// Separate defers ensure that if one release panics the rest still run.
		defer s.release(p)
		batch = append(batch, &block{ptr: p, round: 4 + s.liveProbes, index: i})
	}
	for _, p := range [...]int{0, 6, 17, 42, 49, 55, 56, 62} {
		s.check()
		if free, _ := s.mem(); free < reserve {
			return 0, 0
		}
		for _, obs := range s.native(batch, p, 0) {
			badWords += int64(obs.count)
		}
		// Never turn a bad read into a skip if the budget later changes.
		if badWords > 0 {
			break
		}
	}
	return count * size / mib, badWords
}
