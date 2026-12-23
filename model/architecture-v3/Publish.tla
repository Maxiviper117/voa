---- MODULE Publish ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES model, signals, draft, stage, scene, flight, shown, bad
vars == <<model,signals,draft,stage,scene,flight,shown,bad>>
Val(r) == <<r,2*r,3*r>>
Init ==
 /\ model = 0
 /\ signals = Val(0)
 /\ draft = Val(0)
 /\ stage = 0
 /\ scene = Val(0)
 /\ flight={}
 /\ shown = scene
 /\ bad = FALSE
Begin ==
 /\ stage = 0
 /\ model < 3
 /\ draft' = <<model+1,draft[2],draft[3]>>
 /\ stage' = 1
 /\ UNCHANGED <<model,signals,scene,flight,shown,bad>>
StageA ==
 /\ stage = 1
 /\ draft' = <<draft[1],2*draft[1],draft[3]>>
 /\ stage' = 2
 /\ scene' = IF Mode = 1 THEN draft' ELSE scene
 /\ UNCHANGED <<model,signals,flight,shown,bad>>
StageB ==
 /\ stage = 2
 /\ draft' = <<draft[1],draft[2],3*draft[1]>>
 /\ stage' = 3
 /\ UNCHANGED <<model,signals,scene,flight,shown,bad>>
Commit ==
 /\ stage = 3
 /\ model' = draft[1]
 /\ signals' = draft
 /\ scene' = draft
 /\ stage' = 0
 /\ UNCHANGED <<draft,flight,shown,bad>>
Capture ==
 /\ Cardinality(flight) < 2
 /\ scene \notin flight
 /\ flight' = flight \cup {scene}
 /\ UNCHANGED <<model,signals,draft,stage,scene,shown,bad>>
Present(s) ==
 /\ s \in flight
 /\ flight' = flight \ {s}
 /\ shown' = IF s[1] >= shown[1] \/ Mode = 2 THEN s ELSE shown
 /\ bad' = (bad \/ (s[1] < shown[1] /\ Mode = 2))
 /\ UNCHANGED <<model,signals,draft,stage,scene>>
IllicitWrite ==
 /\ Mode = 3
 /\ signals' = <<signals[1],signals[2]+1,signals[3]>>
 /\ UNCHANGED <<model,draft,stage,scene,flight,shown,bad>>
Next == Begin \/ StageA \/ StageB \/ Commit \/ Capture \/ (\E s \in flight: Present(s)) \/ IllicitWrite
Spec == Init /\ [][Next]_vars
SingleAuthority == signals = Val(model)
AtomicPublication == scene = Val(model) /\ \A s \in flight: s = Val(s[1])
MonotonicPresentation == ~bad
CoherentFrame == shown = Val(shown[1])
====
