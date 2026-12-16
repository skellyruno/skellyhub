package main

import(
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
)
func TestSettingsPreserveNewerExtensionsAcrossSave(t *testing.T){
 root:=filepath.Join(t.TempDir(),"hub")
 t.Setenv("SKELLY_HUB_HOME",root)
 t.Setenv("APPDATA",filepath.Join(t.TempDir(),"appdata"))
 if e:=os.MkdirAll(root,0700);e!=nil{t.Fatal(e)}
 original:=[]byte(`{"ui_scale":85,"device_id":"0123456789abcdef0123456789abcdef","future_settings":{"theme":"future","numbers":[1,2,3]},"installed":{"paid":{"slug":"paid","version":"1.2.3","path":"fixture.vst3","installed_at":"fixture","sha256":"fixture","future_receipt":{"schema":2}}}}`)
 path:=filepath.Join(root,"settings.json")
 if e:=os.WriteFile(path,original,0600);e!=nil{t.Fatal(e)}
 h,e:=newHub();if e!=nil{t.Fatal(e)}
 h.cfg.UIScale=100
 if e=h.saveLocked();e!=nil{t.Fatal(e)}
 read:=func()map[string]json.RawMessage{
  t.Helper();raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
  var fields map[string]json.RawMessage;if e=json.Unmarshal(raw,&fields);e!=nil{t.Fatal(e)};return fields
 }
 check:=func(fields map[string]json.RawMessage,wantReceipt bool){
  t.Helper()
  if string(fields["ui_scale"])!="100"{t.Fatal("known preference not saved")}
  var future struct{Theme string;Numbers []int}
  if json.Unmarshal(fields["future_settings"],&future)!=nil||future.Theme!="future"||len(future.Numbers)!=3{t.Fatal("future preference lost")}
  var entries map[string]map[string]json.RawMessage
  if e:=json.Unmarshal(fields["installed"],&entries);e!=nil{t.Fatal(e)}
  _,ok:=entries["paid"]["future_receipt"];if ok!=wantReceipt{t.Fatal("receipt extension mismatch")}
 }
 check(read(),true)
 h,e=newHub();if e!=nil{t.Fatal(e)}
 check(read(),true)
 old:=h.cfg.Installed["paid"];replacement:=old;replacement.Version="2.0.0"
 h.cfg.Installed["paid"]=replacement
 if e=h.saveLocked();e!=nil{t.Fatal(e)}
 check(read(),false)
 h.cfg.Installed["paid"]=old
 if e=h.saveLocked();e!=nil{t.Fatal(e)}
 check(read(),false)
 delete(h.cfg.Installed,"paid")
 if e=h.saveLocked();e!=nil{t.Fatal(e)}
 check(read(),false)
}
func TestExtensionsCannotOverrideKnownFields(t *testing.T){
 cfg:=Settings{UIScale:85}
 extra:=settingsExtensions{fields:map[string]json.RawMessage{"UI_SCALE":json.RawMessage("100"),"future":json.RawMessage("true")}}
 raw,e:=encodeSettings(cfg,extra);if e!=nil{t.Fatal(e)}
 var out map[string]json.RawMessage
 if e=json.Unmarshal(raw,&out);e!=nil{t.Fatal(e)}
 if string(out["ui_scale"])!="85"||out["UI_SCALE"]!=nil||string(out["future"])!="true"{t.Fatal("extension overwrote known field")}
}
