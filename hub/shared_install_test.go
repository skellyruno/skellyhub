package main
import "testing"
func TestStableReleaseUpgradePolicy(t *testing.T){
 for _,v:=range []string{"","1","1.2","01.2.3","1.2.3-beta","1.2.4294967296","+1.2.3"}{if _,ok:=stableReleaseVersion(v);ok{t.Fatalf("accepted %q",v)}}
 for _,v:=range []string{"0.0.0","1.2.3","1.10.0"}{if _,ok:=stableReleaseVersion(v);!ok{t.Fatalf("rejected %q",v)}}
 for _,c:=range [][4]string{{"1.10.0","a","1.2.9","b"},{"1.2.3","a","1.2.3","b"},{"legacy","a","1.2.3","a"}}{if allowedUpgrade(c[0],c[1],c[2],c[3])==nil{t.Fatalf("accepted %v",c)}}
 for _,c:=range [][4]string{{"","", "1.2.3","a"},{"1.2.3","a","1.2.3","A"},{"1.2.3","a","1.10.0","b"}}{if err:=allowedUpgrade(c[0],c[1],c[2],c[3]);err!=nil{t.Fatal(c,err)}}
}
