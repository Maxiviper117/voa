---- MODULE CPUPresentation ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Tiles == 1..2
VARIABLES src, dst, prior, extent, presentedExtent, valid, dirty, busy, pending, closed
vars == <<src,dst,prior,extent,presentedExtent,valid,dirty,busy,pending,closed>>
Init == /\ src=[t \in Tiles |-> 0] /\ dst=[t \in Tiles |-> 2]
        /\ prior=src /\ extent=0 /\ presentedExtent=1 /\ valid=FALSE
        /\ dirty=Tiles /\ busy=FALSE /\ pending={} /\ closed=FALSE
Edit == /\ ~busy /\ ~closed /\ \E t \in Tiles:
           /\ src'=[src EXCEPT ![t]=1-@]
           /\ dirty'={u \in Tiles:src'[u]#prior[u]}
        /\ UNCHANGED <<dst,prior,extent,presentedExtent,valid,busy,pending,closed>>
Expose == /\ ~busy /\ ~closed /\ dst'=[t \in Tiles |-> 2]
          /\ valid'=IF Mode=1 THEN valid ELSE FALSE
          /\ UNCHANGED <<src,prior,extent,presentedExtent,dirty,busy,pending,closed>>
Resize == /\ ~busy /\ ~closed /\ extent'=1-extent /\ valid'=FALSE
          /\ dst'=[t \in Tiles |-> 2]
          /\ UNCHANGED <<src,prior,presentedExtent,dirty,busy,pending,closed>>
Damage == IF ~valid \/ extent#presentedExtent THEN Tiles ELSE dirty
Begin == /\ ~busy /\ ~closed /\ Damage#{} /\ busy'=TRUE /\ pending'=Damage
         /\ UNCHANGED <<src,dst,prior,extent,presentedExtent,valid,dirty,closed>>
Ack == /\ busy /\ ~closed /\ \E t \in pending:
         /\ dst'=[dst EXCEPT ![t]=src[t]] /\ pending'=pending\{t}
       /\ UNCHANGED <<src,prior,extent,presentedExtent,valid,dirty,busy,closed>>
Complete == /\ busy /\ ~closed /\ (pending={} \/ Mode=4)
            /\ prior'=src /\ presentedExtent'=extent /\ dirty'={}
            /\ valid'=TRUE /\ busy'=FALSE /\ UNCHANGED <<src,dst,extent,pending,closed>>
Fail == /\ busy /\ ~closed /\ pending={} /\ dst'=[t \in Tiles |-> 2]
        /\ prior'=src /\ dirty'={} /\ busy'=FALSE
        /\ valid'=IF Mode=2 THEN valid ELSE FALSE
        /\ UNCHANGED <<src,extent,presentedExtent,pending,closed>>
Close == /\ ~closed /\ (~busy \/ Mode=3) /\ closed'=TRUE /\ valid'=FALSE
         /\ UNCHANGED <<src,dst,prior,extent,presentedExtent,dirty,busy,pending>>
Next == Edit \/ Expose \/ Resize \/ Begin \/ Ack \/ Complete \/ Fail \/ Close \/ (closed /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ (valid /\ ~busy => /\ presentedExtent=extent /\ dst=prior /\ dirty={t \in Tiles:src[t]#prior[t]})
           /\ (~busy => pending={})
           /\ (closed => ~busy)
====
