package core

// A deterministic, explainable advisory policy. No learned probability,
// filesystem mutation, execution, configuration changes or license actions.
type RecoveryAdvice struct {
 Action string `json:"action"`
 Basis string `json:"basis"`
 ArchiveVerified bool `json:"archive_verified"`
 PreviousVerified bool `json:"previous_verified"`
 BlockedCount int `json:"blocked_count"`
 AutomaticExecution bool `json:"automatic_execution"`
}
func adviseRecovery(root string,p ApplicationPolicy,s ApplicationSelection,activeOK bool)RecoveryAdvice{
 a:=RecoveryAdvice{Action:"manual_review",Basis:"insufficient_evidence"}
 blocked,err:=collectBlocked(s)
 if err!=nil{a.Basis="retry_ledger_requires_review";return a}
 a.BlockedCount=len(blocked)
 if s.Repair!=nil&&s.Repair.Phase=="pending"{a.Action="manual_review";a.Basis="repair_interrupted";return a}
 if !activeOK{
  // Pending activation takes precedence: do not stage repairs while the
  // active selection is ambiguous or the journal cannot be resolved.
  if s.Pending!=nil{a.Basis="pending_and_active_unverified";return a}
  if s.Repair!=nil||s.Reconstructed{a.Basis="repair_attempt_requires_review";return a}
  pkg,_,e:=openRecoveryArchive(root,p,s.Active)
  if e==nil{
   pkg.Close();a.ArchiveVerified=true
   a.Action="prepare_reconstruction";a.Basis="selected_tree_unverified_archive_verified";return a
  }
  if s.Previous!=nil{
   if _,_,e=verifyPreviousApplication(root,p,s);e==nil{
    a.PreviousVerified=true;a.Action="review_rollback";a.Basis="selected_unverified_previous_verified";return a
   }
  }
  a.Action="obtain_verified_package";a.Basis="no_verified_local_repair_source";return a
 }
 if s.Pending!=nil{a.Action="recover_pending_selection";a.Basis="verified_active_pending_transaction";return a}
 if s.Failed==nil{a.Action="no_repair";a.Basis="selected_tree_verified";return a}
 // The prior version is ALREADY selected. Do not recommend installing it
 // again. Failure codes distinguish facts from possible root causes.
 a.Action="retain_selected_version";a.Basis="failed_candidate_active_verified"
 if s.Failure==nil{return a}
 switch s.Failure.Reason{
 case "startup_containment_failed","startup_version_mismatch","startup_self_test_failed":
  a.Action="compatibility_review";a.Basis=s.Failure.Reason
 case "authorization_recheck":
  a.Action="authorization_review";a.Basis=s.Failure.Reason
 case "selection_commit_failed":
  a.Action="storage_review";a.Basis=s.Failure.Reason
 }
 return a
}
