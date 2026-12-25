---- MODULE CPUDeferred ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Tiles == 1..2
VARIABLES src, raster, dst, shown, extent, shownExtent, valid, dirty, blocked, requested, captureOK, captured, closed
vars == <<src,raster,dst,shown,extent,shownExtent,valid,dirty,blocked,requested,captureOK,captured,closed>>
Init == /\ src=[t \in Tiles |-> 0] /\ raster=src /\ dst=[t \in Tiles |-> 2] /\ shown=dst
        /\ extent=0 /\ shownExtent=1 /\ valid=FALSE /\ dirty=Tiles
        /\ blocked=FALSE /\ requested=FALSE /\ captureOK=FALSE /\ captured=dst /\ closed=FALSE
Edit == /\ ~closed /\ \E t \in Tiles: src'=[src EXCEPT ![t]=1-@]
        /\ dirty'={t \in Tiles:src'[t]#raster[t]}
        /\ UNCHANGED <<raster,dst,shown,extent,shownExtent,valid,blocked,requested,captureOK,captured,closed>>
Resize == /\ ~closed /\ extent'=1-extent /\ valid'=FALSE /\ captureOK'=FALSE
          /\ UNCHANGED <<src,raster,dst,shown,shownExtent,dirty,blocked,requested,captured,closed>>
Block == /\ ~closed /\ ~blocked /\ blocked'=TRUE /\ UNCHANGED <<src,raster,dst,shown,extent,shownExtent,valid,dirty,requested,captureOK,captured,closed>>
Release == /\ ~closed /\ blocked /\ blocked'=FALSE /\ UNCHANGED <<src,raster,dst,shown,extent,shownExtent,valid,dirty,requested,captureOK,captured,closed>>
Request == /\ ~closed /\ ~requested /\ requested'=TRUE /\ captureOK'=FALSE
           /\ UNCHANGED <<src,raster,dst,shown,extent,shownExtent,valid,dirty,blocked,captured,closed>>
Damage == IF ~valid \/ extent#shownExtent THEN Tiles ELSE dirty
Submit == /\ ~closed /\ ~blocked
          /\ dst'=[t \in Tiles |-> IF t \in Damage THEN src[t] ELSE dst[t]]
          /\ raster'=src /\ dirty'={} /\ shown'=src /\ shownExtent'=extent /\ valid'=TRUE
          /\ captureOK'=requested /\ captured'=(IF requested THEN dst' ELSE captured) /\ requested'=FALSE
          /\ UNCHANGED <<src,extent,blocked,closed>>
Defer == /\ ~closed /\ blocked /\ Damage#{}
         /\ raster'=src /\ dirty'={} /\ valid'=(IF Mode=2 THEN valid ELSE FALSE)
         /\ shown'=(IF Mode=1 THEN src ELSE shown)
         /\ captureOK'=(IF Mode=3 THEN requested ELSE FALSE)
         /\ captured'=(IF Mode=3 /\ requested THEN dst ELSE captured)
         /\ UNCHANGED <<src,dst,extent,shownExtent,blocked,requested,closed>>
Close == /\ ~closed /\ closed'=TRUE /\ valid'=FALSE /\ captureOK'=FALSE
         /\ UNCHANGED <<src,raster,dst,shown,extent,shownExtent,dirty,blocked,requested,captured>>
Next == Edit \/ Resize \/ Block \/ Release \/ Request \/ Submit \/ Defer \/ Close \/ (closed /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ dst=shown
           /\ (valid => /\ shownExtent=extent /\ raster=shown)
           /\ (captureOK => /\ captured=shown /\ ~requested /\ valid)
====
