package firewall

import "time"

type ApplyState struct {
	State       string `json:"state"`
	Desired     uint64 `json:"desired"`
	Applied     uint64 `json:"applied"`
	AttemptedAt int64  `json:"attempted_at"`
	AppliedAt   int64  `json:"applied_at"`
	Error       string `json:"error,omitempty"`
}

func (sv *Service) MarkPending(layer string) uint64 {
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	if sv.states == nil {
		sv.states = map[string]ApplyState{}
	}
	x := sv.states[layer]
	x.Desired++
	x.State = "pending"
	sv.states[layer] = x
	return x.Desired
}
func (sv *Service) Revision(layer string) uint64 {
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	return sv.states[layer].Desired
}
func (sv *Service) RecordApply(layer string, revision uint64, active bool, err error) {
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	if sv.states == nil {
		sv.states = map[string]ApplyState{}
	}
	x := sv.states[layer]
	x.AttemptedAt = time.Now().Unix()
	x.Error = ""
	if revision != x.Desired {
		x.State = "pending"
	} else if err != nil {
		x.State = "error"
		x.Error = err.Error()
		if len(x.Error) > 500 {
			x.Error = x.Error[:500]
		}
	} else if !active {
		x.State = "inactive"
	} else {
		x.State = "applied"
		x.Applied = revision
		x.AppliedAt = x.AttemptedAt
	}
	sv.states[layer] = x
}
func (sv *Service) ApplyStates() map[string]ApplyState {
	sv.stateMu.Lock()
	defer sv.stateMu.Unlock()
	out := map[string]ApplyState{}
	for _, layer := range []string{"kernel", "edge", "cloud"} {
		x, ok := sv.states[layer]
		if !ok {
			x.State = "unknown"
		}
		out[layer] = x
	}
	return out
}
