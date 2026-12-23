---- MODULE Admission ----
EXTENDS Naturals
CONSTANT Bug
VARIABLES enabled, epoch, rev, phase, count, shown, target, accepted
vars == <<enabled,epoch,rev,phase,count,shown,target,accepted>>

\* An event captured on revision zero can be overtaken by two updates.
Init == /\ enabled \in BOOLEAN /\ epoch=0 /\ rev=0 /\ phase="queued"
        /\ count=0 /\ shown=0 /\ target=0 /\ accepted=FALSE

Commit == /\ rev<2 /\ phase="queued"
          /\ rev'=rev+1
          /\ epoch' \in {epoch,epoch+1}
          /\ enabled' \in IF epoch'=epoch THEN {enabled} ELSE BOOLEAN
          /\ UNCHANGED <<phase,count,shown,target,accepted>>

Dispatch == /\ phase="queued"
            /\ accepted'=CASE Bug=1 -> rev=0
                           [] Bug=2 -> TRUE
                           [] OTHER -> epoch=0
            /\ count'=IF accepted' /\ enabled THEN 1 ELSE 0
            /\ target'=rev+count'
            /\ rev'=target'
            /\ phase'=IF Bug=3 /\ count'=0 THEN "stuck" ELSE "ack"
            /\ UNCHANGED <<enabled,epoch,shown>>

Present == /\ shown<rev /\ shown'=rev
           /\ UNCHANGED <<enabled,epoch,rev,phase,count,target,accepted>>

Finish == /\ ((phase="ack" /\ shown>=target) \/
              (Bug=4 /\ phase="queued" /\ shown>0))
          /\ phase'=IF phase="queued" THEN "falseAck" ELSE "done"
          /\ UNCHANGED <<enabled,epoch,rev,count,shown,target,accepted>>

Duplicate == /\ Bug=5 /\ phase="ack" /\ count=1
             /\ count'=2
             /\ UNCHANGED <<enabled,epoch,rev,phase,shown,target,accepted>>
Next == Dispatch \/ Commit \/ Present \/ Finish \/ Duplicate \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars /\ WF_vars(Dispatch) /\ WF_vars(Present) /\ WF_vars(Finish)
Compatible == phase \in {"ack","done"} => accepted=(epoch=0)
ExactReceipt == phase#"falseAck"
Once == count<=1 /\ (count=1 => enabled /\ accepted)
Settles == <>(phase="done")
====
