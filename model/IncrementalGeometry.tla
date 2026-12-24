---- MODULE IncrementalGeometry ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Tiles == 1..3
Shapes == 1..2
Versions == 0..2
VARIABLES phase, rev, old, new, dirty, pending, painted, shown
vars == <<phase, rev, old, new, dirty, pending, painted, shown>>
Footprints == [Shapes -> SUBSET Tiles]
SceneVersions == [Shapes -> Versions]
PixelVector(coverage, versions, tile) ==
   [s \in Shapes |-> IF tile \in coverage[s] THEN versions[s] ELSE 0]
Init ==
  /\ phase = "idle" /\ rev = [s \in Shapes |-> 0]
  /\ old = [s \in Shapes |-> {}] /\ new = old
  /\ dirty = {} /\ pending = {} /\ shown = rev
  /\ painted = [t \in Tiles |-> PixelVector(old,rev,t)]
Begin(s, footprint) ==
  /\ phase = "idle" /\ rev[s]<2
  /\ phase' = "compile"
  /\ rev' = [rev EXCEPT ![s] = @+1]
  /\ new' = [old EXCEPT ![s] = footprint]
  /\ pending' = {s}
  /\ dirty' = IF Mode=1 THEN footprint ELSE old[s] \cup footprint
  /\ UNCHANGED <<old, painted,shown>>
FinishCompile ==
  /\ phase = "compile" /\ phase' = "paint"
  /\ pending' = dirty
  /\ UNCHANGED <<rev,old,new,dirty,painted,shown>>
Paint(t) ==
  /\ phase = "paint" /\ t \in pending
  /\ pending'=pending \ {t}
  /\ painted'=[painted EXCEPT ![t]=PixelVector(new,IF Mode=3 THEN shown ELSE rev,t)]
  /\ UNCHANGED <<phase,rev,old,new,dirty,shown>>
Commit ==
  /\ phase="paint" /\ (pending={} \/ Mode=2)
  /\ phase'="idle" /\ old'=new /\ shown'=rev
  /\ dirty'={} /\ pending'={}
  /\ UNCHANGED <<rev,new,painted>>
Next ==
  \/ (\E s \in Shapes,f \in SUBSET Tiles:Begin(s,f))
  \/ FinishCompile \/ (\E t \in Tiles:Paint(t)) \/ Commit
  \/ (phase="idle" /\ \A s \in Shapes:rev[s]=2 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Safe == phase="idle" => \A t \in Tiles:painted[t]=PixelVector(old,shown,t)
====
