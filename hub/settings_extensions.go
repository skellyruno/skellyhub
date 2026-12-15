package main

import(
 "encoding/json"
 "strings"
)

// Preserve unrecognized fields from a newer Hub version without interpreting
// them or allowing them to override known fields. Receipt extensions belong
// to an exact receipt; never attach them to a replacement or removed plugin.
type receiptExtension struct{
 receipt Receipt
 fields map[string]json.RawMessage
}
type settingsExtensions struct{
 fields map[string]json.RawMessage
 receipts map[string]receiptExtension
}
func unknownFields(raw,known map[string]json.RawMessage)map[string]json.RawMessage{
 extra:=map[string]json.RawMessage{}
 for k,v:=range raw{
  recognized:=false
  for field:=range known{if strings.EqualFold(k,field){recognized=true;break}}
  if !recognized{extra[k]=v}
 }
 return extra
}
func objectFields(value any)(map[string]json.RawMessage,error){
 raw,e:=json.Marshal(value);if e!=nil{return nil,e}
 var out map[string]json.RawMessage
 e=json.Unmarshal(raw,&out)
 return out,e
}
func readSettingsExtensions(raw []byte,cfg Settings)settingsExtensions{
 var input map[string]json.RawMessage
 if json.Unmarshal(raw,&input)!=nil||input==nil{return settingsExtensions{}}
 known,e:=objectFields(Settings{});if e!=nil{return settingsExtensions{}}
 out:=settingsExtensions{fields:unknownFields(input,known),receipts:map[string]receiptExtension{}}
 // Our writer uses canonical field names. If a legacy profile uses
 // case-insensitive aliases, only preserve receipt extensions for an
 // unambiguous installed object.
 var installed json.RawMessage
 for k,v:=range input{if strings.EqualFold(k,"installed"){if installed!=nil{return out};installed=v}}
 var entries map[string]json.RawMessage
 if json.Unmarshal(installed,&entries)!=nil{return out}
 receiptFields,e:=objectFields(Receipt{});if e!=nil{return out}
 for slug,raw:=range entries{
  receipt,ok:=cfg.Installed[slug];if !ok{continue}
  var decoded Receipt
  var fields map[string]json.RawMessage
  if json.Unmarshal(raw,&decoded)!=nil||decoded!=receipt||json.Unmarshal(raw,&fields)!=nil{continue}
  extra:=unknownFields(fields,receiptFields)
  if len(extra)>0{out.receipts[slug]=receiptExtension{receipt,extra}}
 }
 return out
}
func encodeSettings(cfg Settings,extra settingsExtensions)([]byte,error){
 // Retain the existing encoding for ordinary profiles.
 if len(extra.fields)==0&&len(extra.receipts)==0{return json.MarshalIndent(cfg,"","  ")}
 fields,e:=objectFields(cfg);if e!=nil{return nil,e}
 for k,v:=range unknownFields(extra.fields,fields){fields[k]=v}
 if len(extra.receipts)>0&&cfg.Installed!=nil{
  entries:=map[string]json.RawMessage{}
  for slug,receipt:=range cfg.Installed{
   known,e:=objectFields(receipt);if e!=nil{return nil,e}
   if prior,ok:=extra.receipts[slug];ok&&prior.receipt==receipt{
    for k,v:=range unknownFields(prior.fields,known){known[k]=v}
   }
   encoded,e:=json.Marshal(known);if e!=nil{return nil,e};entries[slug]=encoded
  }
  fields["installed"],e=json.Marshal(entries);if e!=nil{return nil,e}
 }
 return json.MarshalIndent(fields,"","  ")
}
