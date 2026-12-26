---- MODULE HostedReceipt ----
EXTENDS Naturals, FiniteSets
CONSTANT Fault
VARIABLES epoch, active, sceneRev, barrier, shownRev, shownEpoch,
          pendingEpoch, pendingRev, pendingFull, mustFull, forceFull, redraw,
          expectedRev, expectedEpoch, badInput, badCoverage, steps
vars == <<epoch,active,sceneRev,barrier,shownRev,shownEpoch,
          pendingEpoch,pendingRev,pendingFull,mustFull,forceFull,redraw,
          expectedRev,expectedEpoch,badInput,badCoverage,steps>>
Init == /\ epoch=0 /\ active=FALSE /\ sceneRev=1 /\ barrier=0
        /\ shownRev=0 /\ shownEpoch=0 /\ expectedRev=0 /\ expectedEpoch=0
        /\ pendingEpoch=0 /\ pendingRev=0 /\ pendingFull=FALSE
        /\ mustFull=TRUE /\ forceFull=TRUE /\ redraw=TRUE
        /\ badInput=FALSE /\ badCoverage=FALSE /\ steps=0
Attach == /\ steps<8 /\ epoch<3
          /\ epoch'=epoch+1 /\ active'=TRUE /\ mustFull'=TRUE /\ forceFull'=TRUE /\ redraw'=TRUE
          /\ steps'=steps+1
          /\ UNCHANGED <<sceneRev,barrier,shownRev,shownEpoch,pendingEpoch,pendingRev,pendingFull,
                         expectedRev,expectedEpoch,badInput,badCoverage>>
Detach == /\ steps<8 /\ active
          /\ active'=FALSE /\ mustFull'=TRUE /\ forceFull'=TRUE /\ redraw'=TRUE /\ steps'=steps+1
          /\ UNCHANGED <<epoch,sceneRev,barrier,shownRev,shownEpoch,pendingEpoch,pendingRev,pendingFull,
                         expectedRev,expectedEpoch,badInput,badCoverage>>
Expose == /\ steps<8 /\ active /\ pendingEpoch=0
          /\ mustFull'=TRUE /\ forceFull'=TRUE /\ redraw'=TRUE /\ steps'=steps+1
          /\ UNCHANGED <<epoch,active,sceneRev,barrier,shownRev,shownEpoch,pendingEpoch,pendingRev,pendingFull,
                         expectedRev,expectedEpoch,badInput,badCoverage>>
ActorReceipt == /\ steps<8 /\ sceneRev<3
                /\ sceneRev'=sceneRev+1 /\ barrier'=sceneRev+1 /\ steps'=steps+1
                /\ UNCHANGED <<epoch,active,shownRev,shownEpoch,pendingEpoch,pendingRev,pendingFull,
                               mustFull,forceFull,redraw,expectedRev,expectedEpoch,badInput,badCoverage>>
Begin == /\ steps<8 /\ active /\ pendingEpoch=0
         /\ pendingEpoch'=epoch /\ pendingRev'=sceneRev /\ pendingFull'=forceFull
         /\ badCoverage'=(badCoverage \/ (mustFull /\ ~forceFull))
         /\ steps'=steps+1
         /\ UNCHANGED <<epoch,active,sceneRev,barrier,shownRev,shownEpoch,mustFull,forceFull,redraw,
                        expectedRev,expectedEpoch,badInput>>
Submit == /\ steps<8 /\ pendingEpoch>0
          /\ \E success \in BOOLEAN:
               LET ok == success /\ active /\ pendingEpoch=epoch
                   accepted == ok \/ (Fault=1 /\ success)
               IN /\ shownRev'=IF accepted THEN pendingRev ELSE shownRev
                  /\ shownEpoch'=IF accepted THEN pendingEpoch ELSE shownEpoch
                  /\ expectedRev'=IF ok THEN pendingRev ELSE expectedRev
                  /\ expectedEpoch'=IF ok THEN pendingEpoch ELSE expectedEpoch
                  /\ mustFull'=~ok /\ forceFull'=(~ok /\ Fault#2)
                  /\ redraw'=~ok
          /\ pendingEpoch'=0 /\ pendingRev'=0 /\ pendingFull'=FALSE /\ steps'=steps+1
          /\ UNCHANGED <<epoch,active,sceneRev,barrier,badInput,badCoverage>>
Input == /\ steps<8 /\ active
         /\ LET eligible == shownEpoch=epoch /\ shownRev>=barrier /\ shownRev>0 /\ ~redraw /\ pendingEpoch=0
             IN /\ (eligible \/ Fault=3)
                /\ badInput'=(badInput \/ ~eligible)
         /\ steps'=steps+1
         /\ UNCHANGED <<epoch,active,sceneRev,barrier,shownRev,shownEpoch,pendingEpoch,pendingRev,pendingFull,
                        mustFull,forceFull,redraw,expectedRev,expectedEpoch,badCoverage>>
WaitSuspended == /\ steps<8 /\ ~active /\ pendingEpoch=0 /\ steps'=steps+1
                 /\ UNCHANGED <<epoch,active,sceneRev,barrier,shownRev,shownEpoch,pendingEpoch,pendingRev,pendingFull,
                                mustFull,forceFull,redraw,expectedRev,expectedEpoch,badInput,badCoverage>>
Next == Attach \/ Detach \/ Expose \/ ActorReceipt \/ Begin \/ Submit \/ Input \/ WaitSuspended \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ shownRev=expectedRev /\ shownEpoch=expectedEpoch /\ ~badInput /\ ~badCoverage
====
