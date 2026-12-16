package core

import (
 "archive/zip"
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
)

// Application staging is deliberately separate from the VST3 mutation lane.
// Each successful stage is immutable and keeps the signed archive for recovery.
// This does not select or launch an active application.
type ApplicationPolicy struct {
 Product [16]byte
 Platform byte
 Entry string // build-pinned filename, no path
 Keys map[uint32]ed25519.PublicKey
}
type StagedApplication struct { Directory, Executable, Version, SHA string }

func appManifest(raw []byte, policy ApplicationPolicy)(ReleaseManifest,error){
 var empty ReleaseManifest
 if (policy.Platform!=WindowsX64Application&&policy.Platform!=WindowsX64Hub)||
    invalidWindowsFilename(policy.Entry)||filepath.Base(policy.Entry)!=policy.Entry||
    !strings.HasSuffix(strings.ToLower(policy.Entry),".exe"){return empty,errors.New("invalid pinned application policy")}
 m,err:=VerifyReleaseManifestForPlatform(raw,policy.Keys,policy.Platform)
 if err!=nil{return empty,err}
 if m.Product!=policy.Product{return empty,errors.New("wrong application identity")}
 // No ambiguous legacy or prerelease names.
 parts:=strings.Split(m.Version,".")
 if len(parts)!=3{return empty,errors.New("invalid stable application version")}
 for _,part:=range parts{
  if len(part)<1||len(part)>10||len(part)>1&&part[0]=='0'{return empty,errors.New("invalid stable application version")}
  var n uint64
  for _,c:=range part{if c<'0'||c>'9'{return empty,errors.New("invalid stable application version")};n=n*10+uint64(c-'0')}
  if n>4294967295{return empty,errors.New("invalid stable application version")}
 }
 return m,nil
}
func appEntries(zr *zip.Reader,entry string)error{
 if len(zr.File)==0||len(zr.File)>MaxEntries{return errors.New("invalid application ZIP entry count")}
 seen:=map[string]bool{};dirs:=map[string]string{};var total uint64;found:=false
 for _,z:=range zr.File{
  name:=strings.TrimSuffix(z.Name,"/")
  parts:=strings.Split(name,"/")
  if len(parts)<1||parts[0]!="app"||len(parts)==1&&!z.FileInfo().IsDir(){return errors.New("application ZIP must contain only app/")}
  for _,part:=range parts{
   if invalidWindowsFilename(part)||len(part)>128{return errors.New("unsafe application ZIP path")}
   // Restrict package paths to portable printable ASCII; avoids Windows
   // Unicode case/normalization aliases in the immutable store.
   for _,c:=range part{if c<32||c>126{return errors.New("nonportable application ZIP path")}}
  }
  canonical:=strings.ToLower(name)
  if seen[canonical]{return errors.New("duplicate application ZIP path")};seen[canonical]=true
  for i:=1;i<len(parts);i++{
   parent:=strings.Join(parts[:i],"/");k:=strings.ToLower(parent)
   if prior,ok:=dirs[k];ok&&prior!=parent{return errors.New("ambiguous application ZIP directory")}
   dirs[k]=parent
  }
  if z.Mode()&os.ModeSymlink!=0||!z.Mode().IsRegular()&&!z.FileInfo().IsDir(){return errors.New("special file in application ZIP")}
  if z.UncompressedSize64>uint64(MaxPackageSize)-total{return errors.New("application expansion limit")}
  total+=z.UncompressedSize64
  if !z.FileInfo().IsDir()&&name=="app/"+entry&&z.UncompressedSize64>0{found=true}
 }
 if !found{return errors.New("missing pinned application executable")}
 return nil
}
func writeSynced(path string,source io.Reader,limit int64)error{
 out,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err}
 n,err:=io.Copy(out,io.LimitReader(source,limit+1))
 if err==nil&&n!=limit{err=errors.New("application file length mismatch")}
 if err==nil{err=out.Sync()}
 closeErr:=out.Close();if err!=nil{return err};return closeErr
}
func openPlain(path string)(*os.File,error){
 before,err:=os.Lstat(path);if err!=nil{return nil,err}
 if !before.Mode().IsRegular(){return nil,errors.New("unsafe application file")}
 f,err:=os.Open(path);if err!=nil{return nil,err}
 after,err:=f.Stat()
 if err!=nil||!os.SameFile(before,after){f.Close();return nil,errors.New("application file changed")}
 return f,nil
}
func verifyApplicationTree(dir string,raw []byte,m ReleaseManifest,entry string)error{
 if err:=plainDirectory(dir);err!=nil{return err}
 meta,err:=openPlain(filepath.Join(dir,"manifest.bin"));if err!=nil{return err}
 saved,err:=io.ReadAll(io.LimitReader(meta,512));meta.Close()
 if err!=nil||string(saved)!=string(raw){return errors.New("stored application manifest mismatch")}
 pkg,err:=openPlain(filepath.Join(dir,"package.zip"));if err!=nil{return err};defer pkg.Close()
 if err=m.VerifyReader(pkg);err!=nil{return err}
 zr,err:=zip.NewReader(pkg,m.Size);if err!=nil{return err}
 if err=appEntries(zr,entry);err!=nil{return err}
 expected:=map[string]bool{"manifest.bin":false,"package.zip":false,"app":true}
 for _,z:=range zr.File{
  name:=strings.TrimSuffix(z.Name,"/");expected[name]=z.FileInfo().IsDir()
  for parent:=filepath.ToSlash(filepath.Dir(name));parent!=".";parent=filepath.ToSlash(filepath.Dir(parent)){expected[parent]=true}
  if z.FileInfo().IsDir(){continue}
  // Parent directories are inspected by WalkDir before a version can be
  // selected; reject reparse/symlink paths in ordinary private managed roots.
  for parent:=filepath.Dir(filepath.FromSlash(name));parent!=".";parent=filepath.Dir(parent){if err=plainDirectory(filepath.Join(dir,parent));err!=nil{return err}}
  f,err:=openPlain(filepath.Join(dir,filepath.FromSlash(name)));if err!=nil{return err}
  h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,int64(z.UncompressedSize64)+1));f.Close()
  if e!=nil||n!=int64(z.UncompressedSize64){return errors.New("staged application file size mismatch")}
  source,err:=z.Open();if err!=nil{return err}
  zh:=sha256.New();_,err=io.Copy(zh,io.LimitReader(source,int64(z.UncompressedSize64)+1));source.Close()
  if err!=nil||string(h.Sum(nil))!=string(zh.Sum(nil)){return errors.New("staged application file integrity mismatch")}
 }
 err=filepath.WalkDir(dir,func(path string,d os.DirEntry,err error)error{
  if err!=nil{return err};if path==dir{return nil}
  rel,err:=filepath.Rel(dir,path);if err!=nil{return err}
  name:=filepath.ToSlash(rel);isDir,ok:=expected[name]
  info,err:=d.Info()
  if err!=nil||!ok||d.IsDir()!=isDir||(!isDir&&!info.Mode().IsRegular()){return errors.New("unexpected staged application entry")}
  delete(expected,name);return nil
 })
 if err!=nil{return err};if len(expected)!=0{return errors.New("missing staged application entries")};return nil
}
func StageApplication(root string,f *os.File,raw []byte,policy ApplicationPolicy)(StagedApplication,error){
 var result StagedApplication
 m,err:=appManifest(raw,policy);if err!=nil{return result,err}
 if f==nil{return result,errors.New("missing signed application archive")}
 if err=m.VerifyReader(io.NewSectionReader(f,0,m.Size+1));err!=nil{return result,err}
 zr,err:=zip.NewReader(f,m.Size);if err!=nil{return result,err}
 if err=appEntries(zr,policy.Entry);err!=nil{return result,err}
 if err=os.MkdirAll(root,0700);err!=nil{return result,err}
 if err=plainDirectory(root);err!=nil{return result,err}
 unlock,err:=lockDirectory(root,".skelly-app.lock");if err!=nil{return result,err};defer unlock()
 versions:=filepath.Join(root,"versions")
 if err=os.MkdirAll(versions,0700);err!=nil{return result,err}
 if err=plainDirectory(versions);err!=nil{return result,err}
 digest:=hex.EncodeToString(m.Digest[:])
 dir:=filepath.Join(versions,hex.EncodeToString(m.Product[:])+"-"+m.Version+"-"+digest)
 result=StagedApplication{dir,filepath.Join(dir,"app",policy.Entry),m.Version,digest}
 if _,err=os.Lstat(dir);err==nil{if err=verifyApplicationTree(dir,raw,m,policy.Entry);err!=nil{return StagedApplication{},err};return result,nil}else if !os.IsNotExist(err){return StagedApplication{},err}
 stage,err:=os.MkdirTemp(versions,".incoming-");if err!=nil{return StagedApplication{},err}
 defer os.RemoveAll(stage)
 if err=writeSynced(filepath.Join(stage,"package.zip"),io.NewSectionReader(f,0,m.Size),m.Size);err!=nil{return StagedApplication{},err}
 if err=writeSynced(filepath.Join(stage,"manifest.bin"),strings.NewReader(string(raw)),int64(len(raw)));err!=nil{return StagedApplication{},err}
 // Extract the verified persistent copy, not the caller's source descriptor.
 pkg,err:=openPlain(filepath.Join(stage,"package.zip"));if err!=nil{return StagedApplication{},err}
 defer pkg.Close()
 if err=m.VerifyReader(pkg);err!=nil{return StagedApplication{},err}
 copyZip,err:=zip.NewReader(pkg,m.Size);if err!=nil{return StagedApplication{},err}
 if err=appEntries(copyZip,policy.Entry);err!=nil{return StagedApplication{},err}
 for _,z:=range copyZip.File{
  dest:=filepath.Join(stage,filepath.FromSlash(z.Name))
  if !isWithin(stage,dest){return StagedApplication{},errors.New("application archive escape")}
  if z.FileInfo().IsDir(){if err=os.MkdirAll(dest,0700);err!=nil{return StagedApplication{},err};continue}
  if err=os.MkdirAll(filepath.Dir(dest),0700);err!=nil{return StagedApplication{},err}
  source,err:=z.Open();if err!=nil{return StagedApplication{},err}
  err=writeSynced(dest,source,int64(z.UncompressedSize64));source.Close()
  if err!=nil{return StagedApplication{},err}
 }
 if err=pkg.Close();err!=nil{return StagedApplication{},err}
 if err=verifyApplicationTree(stage,raw,m,policy.Entry);err!=nil{return StagedApplication{},err}
 if err=os.Rename(stage,dir);err!=nil{return StagedApplication{},fmt.Errorf("cannot commit staged application: %w",err)}
 return result,nil
}

// Abandoned incoming directories never select an active version. Preserve
// them for inspection, rather than deleting unknown recovery files.
func InterruptedApplicationStages(root string)([]string,error){
 versions:=filepath.Join(root,"versions")
 if err:=plainDirectory(versions);os.IsNotExist(err){return nil,nil}else if err!=nil{return nil,err}
 f,err:=os.Open(versions);if err!=nil{return nil,err};defer f.Close()
 var result []string
 for{
  entries,e:=f.ReadDir(128)
  for _,entry:=range entries{if strings.HasPrefix(entry.Name(),".incoming-"){result=append(result,entry.Name());if len(result)>128{return nil,errors.New("too many interrupted application stages")}}}
  if e==io.EOF{return result,nil};if e!=nil{return nil,e}
 }
}
