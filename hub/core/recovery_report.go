package core

import (
 "context"
 "errors"
 "time"
)

// Stable protocol codes shared by the isolated Hub startup and helper.
// Do not persist arbitrary process output, paths, tokens or error strings.
const StartupVersionMismatchExit=41
const StartupHealthFailedExit=42
var ErrStartupVersionMismatch=errors.New("startup version mismatch")
var ErrStartupHealthFailed=errors.New("startup self-test failed")
var ErrStartupContainment=errors.New("startup containment unavailable")
type RecoveryFailure struct {
 Reason string `json:"reason"`
 At int64 `json:"at"`
}
func validRecoveryFailure(f RecoveryFailure)bool{
 if f.At<=0||f.At>253402300799{return false}
 switch f.Reason{
 case "activation_interrupted","startup_timeout","activation_cancelled","startup_version_mismatch","startup_self_test_failed","startup_containment_failed","startup_failed","candidate_integrity","authorization_recheck","baseline_integrity","selection_commit_failed":return true
 }
 return false
}
func probeFailureReason(err error)string{
 switch{
 case errors.Is(err,context.DeadlineExceeded):return "startup_timeout"
 case errors.Is(err,context.Canceled):return "activation_cancelled"
 case errors.Is(err,ErrStartupVersionMismatch):return "startup_version_mismatch"
 case errors.Is(err,ErrStartupHealthFailed):return "startup_self_test_failed"
 case errors.Is(err,ErrStartupContainment):return "startup_containment_failed"
 default:return "startup_failed"
 }
}
type RecoveryReport struct {
 Schema string `json:"schema"`
 Status string `json:"status"`
 Selection ApplicationSelection `json:"selection"`
 ActiveIntegrityVerified bool `json:"active_integrity_verified"`
 ObservedAt int64 `json:"observed_at"`
 Advice RecoveryAdvice `json:"advice"`
}
// Read-only inspection. The report is an advisory local observation, not a
// signed release approval, proof of launch success or filesystem sandbox.
func InspectApplicationRecovery(root string,policy ApplicationPolicy)(RecoveryReport,error){
 report:=RecoveryReport{Schema:"skell-recovery-report-v1",ObservedAt:time.Now().Unix()}
 unlock,err:=withAppLock(root);if err!=nil{return report,err};defer unlock()
 s,err:=readSelection(root);if err!=nil{return report,err}
 report.Selection=s
 if _,_,err=verifySelectedApplication(root,policy,s);err!=nil{
  report.Status="active_integrity_review_required";report.Advice=adviseRecovery(root,policy,s,false);return report,nil
 }
 report.ActiveIntegrityVerified=true
 report.Advice=adviseRecovery(root,policy,s,true)
 switch{
 case s.Pending!=nil:report.Status="interrupted_activation_pending"
 case s.Failed!=nil:report.Status="previous_selection_retained"
 default:report.Status="selected_version_verified"
 }
 return report,nil
}
