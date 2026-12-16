package core

// Bounded local history, kept in the same atomic state replacement as
// selection. It is diagnostic metadata, not authorization or audit proof.
// Eight records fit within the existing 4096-byte canonical journal limit
// even when both versions use maximum-width canonical components.
const maxRecoveryEvents=8
type RecoveryEvent struct {
 Active ApplicationRef `json:"active"`
 Candidate ApplicationRef `json:"candidate"`
 Outcome string `json:"outcome"`
 At int64 `json:"at"`
}
func validRecoveryHistory(events []RecoveryEvent)bool{
 if len(events)>maxRecoveryEvents{return false}
 for _,e:=range events{
  if !validAppRef(e.Active)||!validAppRef(e.Candidate)||!newerApp(e.Candidate.Version,e.Active.Version){return false}
  if e.At<=0||e.At>253402300799{return false}
  if e.Outcome!="activation_succeeded"&&!validRecoveryFailure(RecoveryFailure{Reason:e.Outcome,At:e.At}){return false}
 }
 return true
}
func appendRecoveryEvent(events []RecoveryEvent,event RecoveryEvent)[]RecoveryEvent{
 // Copy: a failed commit must not mutate an earlier in-memory selection.
 start:=0
 if len(events)>=maxRecoveryEvents{start=len(events)-maxRecoveryEvents+1}
 out:=append([]RecoveryEvent(nil),events[start:]...)
 return append(out,event)
}
