package main

import(
 "crypto/ed25519"
 "encoding/hex"
 "errors"
 "net/http"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "strings"
 "skellyhub/core"
)

// Independent build-time trust for the Hub's own managed application store.
// Never accept a path, publisher key or application identity from the UI.
var recoverySelfKeyID,recoverySelfPublicKey,recoverySelfProductID string

func selfRecoveryPolicy()(core.ApplicationPolicy,error){
 var p core.ApplicationPolicy
 k,e:=strconv.ParseUint(recoverySelfKeyID,10,32);if e!=nil||k==0{return p,errors.New("recovery trust not configured")}
 key,e:=hex.DecodeString(recoverySelfPublicKey);if e!=nil||len(key)!=32||strings.Trim(recoverySelfPublicKey,"0")==""{return p,errors.New("recovery trust not configured")}
 id,e:=hex.DecodeString(recoverySelfProductID);if e!=nil||len(id)!=16||strings.Trim(recoverySelfProductID,"0")==""{return p,errors.New("recovery trust not configured")}
 copy(p.Product[:],id);p.Platform=core.WindowsX64Hub;p.Entry="SkellyHub.exe"
 p.Keys=map[uint32]ed25519.PublicKey{uint32(k):key}
 return p,nil
}

func (a *Hub) handleRecoveryReport(w http.ResponseWriter,r *http.Request){
 // POST under existing local request-token boundary. No mutation or inputs.
 a.mu.Lock();configRecovered:=a.startupWarning!="";a.mu.Unlock()
 if runtime.GOOS!="windows"{jsonResponse(w,200,map[string]any{"status":"not_configured","configuration_review":configRecovered});return}
 policy,e:=selfRecoveryPolicy();if e!=nil{jsonResponse(w,200,map[string]any{"status":"not_configured","configuration_review":configRecovered});return}
 home,e:=os.UserConfigDir();if e!=nil{jsonError(w,503,"Recovery store unavailable");return}
 root:=filepath.Join(home,"Skelly","ApplicationStore",hex.EncodeToString(policy.Product[:]))
 if _,e=os.Lstat(root);os.IsNotExist(e){jsonResponse(w,200,map[string]any{"status":"not_initialized","configuration_review":configRecovered});return}else if e!=nil{jsonError(w,503,"Recovery store unavailable");return}
 report,e:=core.InspectApplicationRecovery(root,policy)
 if e!=nil{jsonError(w,409,"Recovery inspection requires review; no application changed");return}
 jsonResponse(w,200,struct{core.RecoveryReport;ConfigurationReview bool `json:"configuration_review"`}{report,configRecovered})
}
