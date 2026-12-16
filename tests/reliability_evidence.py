"""Unsigned, privacy-minimized regression evidence for the Windows Hub CI.

Only explicit test execution events count. A green package, cached result,
skipped test or imported customer recovery record cannot satisfy a requirement.
The report is not an attestation, release approval or production health claim.
"""
from __future__ import annotations
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

MAX_LOG=64*1024*1024
MAX_LINE=1024*1024
BASELINE="fa787efddcc14cecd24cedc5b8dc4a295ae63549"
BASELINE_RUN=49547677221
CORE="skellyhub/core"
HUB="skellyhub"
# Reviewed regression cases, not a corpus of independent customer incidents.
# Each case is deliberately tied to the exact test contract and lane.
# Requirements can be expanded only by reviewed source changes.
CASES={
 "receipt_write_failure":("race",HUB,("TestUninstallHandlerRollsBackReceiptWhenSettingsCannotBeSaved",)),
 "settings_preservation":("race",HUB,("TestCorruptSettingsAreBackedUpBeforeRecovery",)),
 "rollback_integrity":("race",HUB,("TestExplicitRollbackInstallationAndReceiptFailure",)),
 "activation_interruption":("race",CORE,("TestInterruptedApplicationActivationProcess",)),
 "startup_failure":("race",CORE,("TestApplicationSelectionHealthFailureAndRecovery","TestApplicationSelectionHealthFailureAndRecovery/failure","TestApplicationSelectionHealthFailureAndRecovery/timeout","TestActualStagedApplicationLaunchHealth")),
 "authorization_and_tamper":("race",CORE,("TestApplicationSelectionHealthFailureAndRecovery","TestApplicationSelectionHealthFailureAndRecovery/withdrawn","TestApplicationSelectionHealthFailureAndRecovery/corrupt")),
 "retry_quarantine":("race",CORE,("TestRetryLedgerSurvivesAnotherFailureAndHistoryEviction","TestRetryLedgerCapacityAndLegacyImport")),
 "verified_reconstruction":("race",CORE,("TestReconstructExactSelectedApplication","TestRepairRejectsPendingAndWrongManifest","TestRecoveryAdviceVerifiedSources")),
 "self_healing":("race",CORE,("TestSelfHealingTransaction","TestSelfHealingTransaction/healthy","TestSelfHealingTransaction/startup","TestSelfHealingTransaction/authorization","TestSelfHealingTransaction/tamper","TestSelfHealingTransaction/interrupted","TestHealthyApplicationDoesNotRepair")),
 "contained_startup":("race",CORE,("TestWindowsStartupContainment",)),
 "exact_hub_version":("actual_hub",CORE,("TestActualHubStartupProbe",)),
}
TERMINAL={"pass","fail","skip"}
class EvidenceError(ValueError): pass

def require(ok,msg):
    if not ok: raise EvidenceError(msg)

def strict_object(pairs):
    d={}
    for k,v in pairs:
        require(k not in d,"duplicate event field")
        d[k]=v
    return d

def read_events(path,required):
    """Require exactly one run and terminal pass for each named test and
    a successful package completion. Unrelated skipped fixture tests are OK.
    Bound resource consumption and discard raw output entirely."""
    states={}
    packages={}
    failed=False
    total=0
    with Path(path).open("rb") as f:
        while True:
            line=f.readline(MAX_LINE+1)
            if not line: break
            total+=len(line)
            require(total<=MAX_LOG and len(line)<=MAX_LINE,"test stream exceeds bounds")
            try:
                e=json.loads(line.decode("utf-8-sig"),object_pairs_hook=strict_object)
            except (UnicodeError,ValueError) as exc:
                raise EvidenceError("invalid Go test event stream") from exc
            require(type(e) is dict and type(e.get("Action")) is str,"invalid event")
            action=e["Action"]
            # Go toolchain errors and package/test failures must not be ignored.
            if action in ("fail","build-fail"): failed=True
            package=e.get("Package")
            test=e.get("Test")
            if type(package) is not str: continue
            if test is None and package in {p for p,_ in required}:
                if action=="start":
                    require(package not in packages,"duplicate package start")
                    packages[package]="start"
                elif action in TERMINAL:
                    require(packages.get(package)=="start","unexpected package terminal")
                    packages[package]=action
                continue
            if type(test) is not str or (package,test) not in required: continue
            key=(package,test)
            if action=="run":
                require(key not in states,"duplicate required test run")
                require(packages.get(package)=="start","test outside active package")
                states[key]="run"
            elif action in TERMINAL:
                require(states.get(key)=="run" and packages.get(package)=="start","unexpected required test terminal")
                states[key]=action
    require(not failed,"test stream contains failure")
    return {key:states.get(key)=="pass" and packages.get(key[0])=="pass" for key in required}

def evaluate(race,actual_hub,commit,run,attempt):
    require(type(commit) is str and re.fullmatch("[0-9a-f]{40}",commit) and any(c!="0" for c in commit),"exact checkout SHA required")
    require(type(run) is int and 0<run<2**53 and type(attempt) is int and 0<attempt<2**31,"invalid CI identity")
    observed={}
    for lane,path in (("race",race),("actual_hub",actual_hub)):
        required={(p,t) for l,p,tests in CASES.values() if l==lane for t in tests}
        observed[lane]=read_events(path,required)
    cases={}
    for name,(lane,p,tests) in CASES.items():
        missing=[t for t in tests if not observed[lane][p,t]]
        cases[name]={"lane":lane,"package":p,"required":list(tests),"missing":missing,"status":"passed" if not missing else "missing"}
    return {"schema":"skell-reliability-evidence-v1","trust":"unsigned_ci_observation_only",
        "repository":"skellyruno/skellyhub","checkout":commit,"run":run,"attempt":attempt,
        "reference":{"commit":BASELINE,"run":BASELINE_RUN},
        "cases":cases,"all_required_passed":all(c["status"]=="passed" for c in cases.values())}

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--race",required=True)
    ap.add_argument("--actual-hub",required=True)
    ap.add_argument("--run",required=True,type=int)
    ap.add_argument("--attempt",required=True,type=int)
    ap.add_argument("--expected-checkout",required=True)
    ap.add_argument("--out",required=True,type=Path)
    args=ap.parse_args()
    try:
        commit=subprocess.check_output(["git","rev-parse","HEAD"],text=True,timeout=10).strip()
        require(commit==args.expected_checkout,"CI checkout mismatch")
        result=evaluate(args.race,args.actual_hub,commit,args.run,args.attempt)
        raw=(json.dumps(result,sort_keys=True,indent=2)+"\n").encode("ascii")
        with args.out.open("xb") as f: f.write(raw)
        print("Reliability evidence SHA256:",hashlib.sha256(raw).hexdigest())
        for name,c in result["cases"].items(): print(name,c["status"])
        return 0 if result["all_required_passed"] else 1
    except (OSError,ValueError,subprocess.SubprocessError):
        print("Reliability evidence invalid or unavailable",file=sys.stderr)
        return 1

if __name__=="__main__": raise SystemExit(main())
