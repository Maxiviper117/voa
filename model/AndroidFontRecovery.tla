---- MODULE AndroidFontRecovery ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
\* One edit or preedit is offered before strict shaping rejection. The
\* actor correction is not a replay; current native post is the receipt.
VARIABLES phase, epoch, redraw, postedEpoch, postedRedraw, ready, oldTicket, edits, committed, recovered, strict, acceptedOld, actions
vars == <<phase,epoch,redraw,postedEpoch,postedRedraw,ready,oldTicket,edits,committed,recovered,strict,acceptedOld,actions>>
Init == /\ phase=0 /\ epoch=1 /\ redraw=1 /\ postedEpoch=1 /\ postedRedraw=1 /\ ready=TRUE
        /\ oldTicket=FALSE /\ edits=0 /\ committed=FALSE /\ recovered=0 /\ strict=TRUE
        /\ acceptedOld=FALSE /\ actions=0
Edit == /\ phase=0 /\ ready /\ phase'=1 /\ committed' \in BOOLEAN
        /\ edits'=IF committed' THEN 1 ELSE 0
        /\ UNCHANGED <<epoch,redraw,postedEpoch,postedRedraw,ready,oldTicket,recovered,strict,acceptedOld,actions>>
Reject == /\ phase=1 /\ phase'=2 /\ redraw'=redraw+1 /\ ready'=IF Mode=1 THEN TRUE ELSE FALSE
          /\ UNCHANGED <<epoch,postedEpoch,postedRedraw,oldTicket,edits,committed,recovered,strict,acceptedOld,actions>>
Exposure == /\ phase \in {2,3} /\ redraw<5 /\ redraw'=redraw+1 /\ ready'=FALSE
            /\ UNCHANGED <<phase,epoch,postedEpoch,postedRedraw,oldTicket,edits,committed,recovered,strict,acceptedOld,actions>>
Resize == /\ phase \in {2,3} /\ epoch<3 /\ redraw<5 /\ epoch'=epoch+1 /\ redraw'=redraw+1 /\ ready'=FALSE
          /\ oldTicket'=TRUE /\ UNCHANGED <<phase,postedEpoch,postedRedraw,edits,committed,recovered,strict,acceptedOld,actions>>
OldAction == /\ phase \in {2,3} /\ oldTicket /\ ~acceptedOld
             /\ acceptedOld'=IF Mode=2 THEN TRUE ELSE FALSE
             /\ UNCHANGED <<phase,epoch,redraw,postedEpoch,postedRedraw,ready,oldTicket,edits,committed,recovered,strict,actions>>
Correct == /\ phase=2 /\ phase'=3 /\ recovered'=1 /\ strict'=FALSE
           /\ edits'=IF Mode=3 THEN edits+1 ELSE edits
           /\ UNCHANGED <<epoch,redraw,postedEpoch,postedRedraw,ready,oldTicket,committed,acceptedOld,actions>>
Post == /\ phase=3 /\ phase'=4
        /\ postedEpoch'=IF Mode=4 THEN postedEpoch ELSE epoch
        /\ postedRedraw'=IF Mode=6 THEN postedRedraw ELSE redraw
        /\ ready'=IF Mode=5 THEN FALSE ELSE TRUE
        /\ UNCHANGED <<epoch,redraw,oldTicket,edits,committed,recovered,strict,acceptedOld,actions>>
Action == /\ phase=4 /\ ready /\ postedEpoch=epoch /\ postedRedraw=redraw /\ actions=0
          /\ actions'=1 /\ phase'=5
          /\ UNCHANGED <<epoch,redraw,postedEpoch,postedRedraw,ready,oldTicket,edits,committed,recovered,strict,acceptedOld>>
Next == Edit \/ Reject \/ Exposure \/ Resize \/ OldAction \/ Correct \/ Post \/ Action \/ (phase=5 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correctness == /\ edits=(IF committed THEN 1 ELSE 0) /\ ~acceptedOld
               /\ (phase \in {2,3} => ~ready)
               /\ (phase>=4 => ready /\ postedEpoch=epoch /\ postedRedraw=redraw /\ recovered=1 /\ ~strict)
               /\ (actions=1 => phase=5 /\ postedEpoch=epoch /\ postedRedraw=redraw)
====
