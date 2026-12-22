---- MODULE Isolation ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES latest, chosen, highest, phase, frames, atBlock
vars == <<latest,chosen,highest,phase,frames,atBlock>>
Init ==
 /\ latest = 0
 /\ chosen = 0
 /\ highest = 0
 /\ phase = "ready"
 /\ frames = 0
 /\ atBlock = 0
Block ==
 /\ phase = "ready"
 /\ latest = 0
 /\ phase' = "busy"
 /\ latest' = 1
 /\ atBlock' = frames
 /\ UNCHANGED <<chosen,highest,frames>>
Recover ==
 /\ phase = "busy"
 /\ phase' = "recovered"
 /\ latest' = 2
 /\ UNCHANGED <<chosen,highest,frames,atBlock>>
Consume ==
 /\ chosen < latest
 /\ chosen' = latest
 /\ highest' = latest
 /\ UNCHANGED <<latest,phase,frames,atBlock>>
ReplayStale ==
 /\ Mode = 1
 /\ chosen > 0
 /\ chosen' = chosen - 1
 /\ UNCHANGED <<latest,highest,phase,frames,atBlock>>
Render ==
 /\ chosen > 0
 /\ frames < 3
 /\ (phase # "busy" \/ Mode # 2)
 /\ frames' = frames + 1
 /\ UNCHANGED <<latest,chosen,highest,phase,atBlock>>
Next == Block \/ Recover \/ Consume \/ ReplayStale \/ Render
Spec == Init /\ [][Next]_vars
Monotonic == chosen = highest
NoBusyFrames == ~(phase = "busy" /\ frames > atBlock)
====
