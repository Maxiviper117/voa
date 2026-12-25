---- MODULE IMEOwner ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,
          actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
          refShadow,refDirty,acks,refAcks,writes,refWrites,public,disclosed,steps
vars == <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,
          actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
          refShadow,refDirty,acks,refAcks,writes,refWrites,public,disclosed,steps>>
(* Small documents represented by 0,1,2. Native edit/query never changes actor.
   A pending transaction captures the exact candidate and owner revision.
   A real actor receipt has a generation, revision, serial and candidate. *)
Init == /\ ownerGen=1 /\ ownerRev=1 /\ actorGen=1 /\ actorRev=1 /\ actorSerial=0 /\ serial=0 /\ depth=0
        /\ actor=0 /\ shadow=0 /\ base=0 /\ dirty=FALSE /\ pending=0 /\ target=0 /\ outstanding=0 /\ sentDepth=0
        /\ refShadow=0 /\ refDirty=FALSE /\ acks=0 /\ refAcks=0 /\ writes=0 /\ refWrites=0
        /\ public=TRUE /\ disclosed=FALSE /\ steps=0
Native == /\ public /\ steps<8
          /\ \E value \in 0..2:
             /\ shadow'=value /\ refShadow'=value /\ dirty'=TRUE /\ refDirty'=TRUE
             /\ actor'=(IF Mode=1 THEN value ELSE actor)
             /\ writes'=(IF Mode=1 THEN writes+1 ELSE writes)
             /\ steps'=steps+1
             /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,base,pending,target,outstanding,sentDepth,
                            acks,refAcks,refWrites,public,disclosed>>
Begin == /\ steps<8 /\ depth<2 /\ depth'=depth+1 /\ steps'=steps+1
         /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
                        refShadow,refDirty,acks,refAcks,writes,refWrites,public,disclosed>>
End == /\ steps<8 /\ depth>0 /\ depth'=depth-1 /\ steps'=steps+1
       /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
                      refShadow,refDirty,acks,refAcks,writes,refWrites,public,disclosed>>
Send == /\ steps<8 /\ dirty /\ (depth=0 \/ Mode=2) /\ (pending=0 \/ Mode=3)
        /\ serial'=serial+1 /\ pending'=serial+1 /\ target'=shadow /\ sentDepth'=depth
        /\ outstanding'=outstanding+1 /\ dirty'=FALSE /\ refDirty'=FALSE /\ steps'=steps+1
        /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,depth,actor,shadow,base,
                       refShadow,acks,refAcks,writes,refWrites,public,disclosed>>
Apply == /\ steps<8 /\ pending#0 /\ actorGen=ownerGen /\ actorRev=ownerRev
         /\ \E allowed \in BOOLEAN:
           /\ actor'=(IF allowed THEN target ELSE actor)
           /\ actorGen'=(IF allowed THEN actorGen ELSE actorGen+1)
           /\ actorRev'=(IF allowed THEN actorRev+1 ELSE 1)
           /\ actorSerial'=(IF allowed THEN pending ELSE 0)
           /\ writes'=(IF allowed THEN writes+1 ELSE writes)
           /\ refWrites'=(IF allowed THEN refWrites+1 ELSE refWrites)
           /\ steps'=steps+1
           /\ UNCHANGED <<ownerGen,ownerRev,serial,depth,shadow,base,dirty,pending,target,outstanding,sentDepth,
                          refShadow,refDirty,acks,refAcks,public,disclosed>>
Exact == pending#0 /\ actorGen=ownerGen /\ actorRev=ownerRev+1 /\ actorSerial=pending /\ actor=target
Ack == /\ steps<8 /\ Exact
       /\ ownerRev'=actorRev /\ base'=actor /\ pending'=0 /\ outstanding'=0
       /\ shadow'=(IF dirty /\ Mode#5 THEN shadow ELSE actor)
       /\ refShadow'=(IF refDirty THEN refShadow ELSE actor)
       /\ acks'=acks+1 /\ refAcks'=refAcks+1 /\ steps'=steps+1
       /\ UNCHANGED <<ownerGen,actorGen,actorRev,actorSerial,serial,depth,actor,dirty,target,sentDepth,
                      refDirty,writes,refWrites,public,disclosed>>
Stale == /\ steps<8 /\ pending#0
         /\ acks'=(IF Mode=4 THEN acks+1 ELSE acks)
         /\ pending'=(IF Mode=4 THEN 0 ELSE pending)
         /\ outstanding'=(IF Mode=4 THEN 0 ELSE outstanding)
         /\ steps'=steps+1
         /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,actor,shadow,base,dirty,target,sentDepth,
                        refShadow,refDirty,refAcks,writes,refWrites,public,disclosed>>
Mismatch == /\ steps<8 /\ (actorGen#ownerGen \/ actorRev>ownerRev) /\ ~Exact
            /\ ownerGen'=actorGen /\ ownerRev'=actorRev /\ base'=actor /\ pending'=0 /\ outstanding'=0 /\ depth'=0
            /\ shadow'=(IF Mode=6 THEN shadow ELSE actor) /\ dirty'=(IF Mode=6 THEN dirty ELSE FALSE)
            /\ refShadow'=actor /\ refDirty'=FALSE /\ steps'=steps+1
            /\ UNCHANGED <<actorGen,actorRev,actorSerial,serial,actor,target,sentDepth,acks,refAcks,writes,refWrites,public,disclosed>>
Barrier == /\ steps<8 /\ pending#0 /\ actorGen=ownerGen /\ actorRev=ownerRev
           /\ pending'=0 /\ outstanding'=0 /\ depth'=0
           /\ shadow'=(IF Mode=11 THEN shadow ELSE base) /\ dirty'=(IF Mode=11 THEN dirty ELSE FALSE)
           /\ refShadow'=base /\ refDirty'=FALSE /\ steps'=steps+1
           /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,actor,base,target,sentDepth,
                          acks,refAcks,writes,refWrites,public,disclosed>>
Foreign == /\ steps<8 /\ pending#0 /\ actorGen=ownerGen
           /\ \E staleSerial,wrongValue \in BOOLEAN:
              /\ staleSerial \/ wrongValue
              /\ acks'=(IF (Mode=7 /\ staleSerial) \/ (Mode=8 /\ wrongValue) THEN acks+1 ELSE acks)
              /\ steps'=steps+1
              /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
                             refShadow,refDirty,refAcks,writes,refWrites,public,disclosed>>
Handoff == /\ steps<8 /\ actorGen'=actorGen+1 /\ actorRev'=1 /\ actorSerial'=0
           /\ public'=FALSE /\ disclosed'=FALSE /\ steps'=steps+1
           /\ UNCHANGED <<ownerGen,ownerRev,serial,depth,actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
                          refShadow,refDirty,acks,refAcks,writes,refWrites>>
Retired == /\ steps<8 /\ pending#0 /\ actorGen#ownerGen
           /\ acks'=(IF Mode=9 THEN acks+1 ELSE acks) /\ steps'=steps+1
           /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
                          refShadow,refDirty,refAcks,writes,refWrites,public,disclosed>>
Query == /\ steps<8 /\ disclosed'=(public \/ Mode=10) /\ steps'=steps+1
         /\ UNCHANGED <<ownerGen,ownerRev,actorGen,actorRev,actorSerial,serial,depth,actor,shadow,base,dirty,pending,target,outstanding,sentDepth,
                        refShadow,refDirty,acks,refAcks,writes,refWrites,public>>
Next == Native \/ Begin \/ End \/ Send \/ Apply \/ Ack \/ Stale \/ Mismatch \/ Barrier \/ Foreign \/ Handoff \/ Retired \/ Query \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ writes=refWrites /\ sentDepth=0 /\ outstanding<=1 /\ acks=refAcks
           /\ shadow=refShadow /\ dirty=refDirty /\ (~public => ~disclosed)
====
