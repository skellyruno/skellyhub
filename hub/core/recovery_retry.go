package core

import "errors"

const maxBlockedCandidates=32
var ErrCandidateBlocked=errors.New("failed candidate requires operator review")
var ErrRecoveryCapacity=errors.New("recovery ledger full; operator review required")

func containsBlocked(list []ApplicationRef,r ApplicationRef)bool{
 for _,x:=range list{if x==r{return true}}
 return false
}
func validBlockedCandidates(s ApplicationSelection)bool{
 if len(s.Blocked)>maxBlockedCandidates{return false}
 for i,r:=range s.Blocked{
  if !validAppRef(r)||!newerApp(r.Version,s.Active.Version)||containsBlocked(s.Blocked[:i],r){return false}
 }
 return true
}
func eligibleBlocked(list []ApplicationRef,active ApplicationRef)[]ApplicationRef{
 var out []ApplicationRef
 for _,r:=range list{if newerApp(r.Version,active.Version){out=append(out,r)}}
 return out
}
func blockCandidate(list []ApplicationRef,r ApplicationRef)([]ApplicationRef,error){
 if !validAppRef(r){return nil,errors.New("invalid candidate")}
 if containsBlocked(list,r){return list,nil}
 if len(list)>=maxBlockedCandidates{return nil,ErrRecoveryCapacity}
 out:=append([]ApplicationRef(nil),list...)
 return append(out,r),nil
}
// Import the still-eligible failures from legacy journals, then keep them
// independently of the eight-entry display history. Successful upgrades may
// prune only candidates no longer eligible for ordinary upgrades.
func collectBlocked(s ApplicationSelection)([]ApplicationRef,error){
 out:=eligibleBlocked(s.Blocked,s.Active)
 add:=func(r ApplicationRef)error{
  if !newerApp(r.Version,s.Active.Version){return nil}
  var e error;out,e=blockCandidate(out,r);return e
 }
 if s.Failed!=nil{if e:=add(*s.Failed);e!=nil{return nil,e}}
 for _,e:=range s.History{if e.Outcome!="activation_succeeded"{if err:=add(e.Candidate);err!=nil{return nil,err}}}
 return out,nil
}
