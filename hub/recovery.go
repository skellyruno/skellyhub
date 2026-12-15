package main

import (
 "fmt"
 "path/filepath"
 "strings"
 "skellyhub/core"
)

// Startup is serialized by LockHubProfile in main. Tests use isolated roots.
func(a *Hub) recoverInterrupted(){
 seen:=map[string]bool{}
 for _,root:=range []string{systemVST3Dir(),userVST3Dir()}{
  key:=strings.ToLower(filepath.Clean(root));if seen[key]{continue};seen[key]=true
  receipts:=map[string]string{};duplicates:=map[string]bool{}
  for _,r:=range a.cfg.Installed{
   if !safeManagedPath(root,r.Path){continue}
   bundle:=strings.ToLower(filepath.Base(r.Path))
   if _,exists:=receipts[bundle];exists{duplicates[bundle]=true}
   receipts[bundle]=strings.ToLower(r.SHA)
  }
  for bundle:=range duplicates{delete(receipts,bundle)}
  result,err:=core.RecoverInterruptedInstalls(root,receipts)
  if result.Restored>0{a.startupWarning+=" "+fmt.Sprintf("Recovered %d previously installed plugin(s). Staged recovery files were preserved.",result.Restored)}
  if err!=nil||result.Review>0{a.startupWarning+=" Interrupted plugin operation requires review. Existing files and licenses were preserved; installation is blocked in the affected folder."}
 }
 a.startupWarning=strings.TrimSpace(a.startupWarning)
}
