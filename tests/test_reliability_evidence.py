import json
from pathlib import Path
import tempfile
import unittest
from reliability_evidence import CASES, evaluate, EvidenceError

def fixture(lane):
    events=[]
    packages={}
    for l,p,tests in CASES.values():
        if l==lane: packages.setdefault(p,set()).update(tests)
    for p,tests in sorted(packages.items()):
        events.append({"Action":"start","Package":p})
        for t in sorted(tests):
            events.extend([{"Action":"run","Package":p,"Test":t},{"Action":"pass","Package":p,"Test":t}])
        events.append({"Action":"pass","Package":p})
    return events

class ReliabilityEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.a=Path(self.tmp.name)/"race.jsonl"
        self.b=Path(self.tmp.name)/"actual.jsonl"
        self.race=fixture("race")
        self.actual=fixture("actual_hub")
    def report(self):
        for path,events in ((self.a,self.race),(self.b,self.actual)):
            path.write_text("".join(json.dumps(e)+"\n" for e in events),encoding="utf-8")
        return evaluate(self.a,self.b,"a"*40,123,1)
    def test_complete_and_minimized(self):
        self.race.insert(1,{"Action":"output","Package":"skellyhub","Output":"private-token-not-for-export"})
        r=self.report()
        self.assertTrue(r["all_required_passed"])
        self.assertEqual(len(r["cases"]),11)
        self.assertNotIn("private-token",json.dumps(r))
        self.assertEqual(r["trust"],"unsigned_ci_observation_only")
    def test_skipped_or_missing_required_subtest(self):
        for e in self.race:
            if e.get("Test")=="TestSelfHealingTransaction/tamper" and e["Action"]=="pass":e["Action"]="skip"
        r=self.report()
        self.assertFalse(r["all_required_passed"])
        self.assertEqual(r["cases"]["self_healing"]["missing"],["TestSelfHealingTransaction/tamper"])
        self.actual=[{"Action":"start","Package":"skellyhub/core"},{"Action":"pass","Package":"skellyhub/core"}]
        self.assertEqual(self.report()["cases"]["exact_hub_version"]["status"],"missing")
    def test_duplicate_and_out_of_order_fail(self):
        self.actual.insert(2,dict(self.actual[1]))
        with self.assertRaises(EvidenceError):self.report()
        self.actual=fixture("actual_hub")
        self.actual[1],self.actual[2]=self.actual[2],self.actual[1]
        with self.assertRaises(EvidenceError):self.report()
    def test_failure_and_partial_package(self):
        self.race.append({"Action":"fail","Package":"skellyhub/other"})
        with self.assertRaises(EvidenceError):self.report()
        self.race=fixture("race")
        self.actual.pop()
        self.assertFalse(self.report()["all_required_passed"])
    def test_wrong_lane_does_not_satisfy(self):
        self.actual=fixture("race")
        self.assertFalse(self.report()["all_required_passed"])
    def test_malformed_json_and_duplicate_keys(self):
        self.a.write_text('{"Action":"start","Action":"pass"}\n')
        self.b.write_text("")
        with self.assertRaises(EvidenceError):evaluate(self.a,self.b,"a"*40,123,1)
    def test_short_commit_rejected(self):
        self.report()
        with self.assertRaises(EvidenceError):evaluate(self.a,self.b,"abc",123,1)

if __name__=="__main__":unittest.main()
