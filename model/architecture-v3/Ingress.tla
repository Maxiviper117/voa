---- MODULE Ingress ----
EXTENDS Naturals, Sequences, FiniteSets
CONSTANT Mode
VARIABLES live, input, completion, phase, arrived, accepted, retired, bad
vars == <<live,input,completion,phase,arrived,accepted,retired,bad>>
Init ==
 /\ live = TRUE
 /\ input = 0
 /\ completion = 0
 /\ phase = <<"running","running">>
 /\ arrived = {}
 /\ accepted = {}
 /\ retired = {}
 /\ bad = FALSE
Input ==
 /\ live /\ input = 0
 /\ input' = 1
 /\ UNCHANGED <<live,completion,phase,arrived,accepted,retired,bad>>
InputDrain ==
 /\ input = 1
 /\ input' = 0
 /\ UNCHANGED <<live,completion,phase,arrived,accepted,retired,bad>>
Finish(i) ==
 /\ live /\ phase[i] = "running"
 /\ arrived' = arrived \cup {i}
 /\ phase' = [phase EXCEPT ![i] = "waiting"]
 /\ UNCHANGED <<live,input,completion,accepted,retired,bad>>
Admit(i) ==
 /\ live /\ phase[i] = "waiting"
 /\ completion = 0
 /\ completion' = i
 /\ phase' = [phase EXCEPT ![i] = "queued"]
 /\ UNCHANGED <<live,input,arrived,accepted,retired,bad>>
DropWhenFull(i) ==
 /\ Mode = 1 /\ live /\ phase[i] = "waiting"
 /\ (completion # 0 \/ input = 1)
 /\ phase' = [phase EXCEPT ![i] = "lost"]
 /\ UNCHANGED <<live,input,completion,arrived,accepted,retired,bad>>
Drain ==
 /\ completion # 0
 /\ (live \/ Mode = 3)
 /\ LET i == completion IN
    /\ phase' = [phase EXCEPT ![i] = "delivered"]
    /\ accepted' = accepted \cup {i}
    /\ bad' = (bad \/ ~live \/ i \in accepted)
 /\ completion' = 0
 /\ UNCHANGED <<live,input,arrived,retired>>
Stop ==
 /\ live
 /\ live' = FALSE
 /\ input' = 0
 /\ completion' = IF Mode = 3 THEN completion ELSE 0
 /\ retired' = retired \cup {i \in 1..2: phase[i] \notin {"delivered"} /\ (Mode # 2 \/ phase[i] # "waiting")}
 /\ phase' = <<IF phase[1] = "delivered" \/ (Mode = 2 /\ phase[1] = "waiting") THEN phase[1] ELSE "retired",
                 IF phase[2] = "delivered" \/ (Mode = 2 /\ phase[2] = "waiting") THEN phase[2] ELSE "retired">>
 /\ UNCHANGED <<arrived,accepted,bad>>
Next == Input \/ InputDrain \/ (\E i \in 1..2: Finish(i) \/ Admit(i) \/ DropWhenFull(i)) \/ Drain \/ Stop
Spec == Init /\ [][Next]_vars
NoLoss == \A i \in arrived: i \in accepted \/ i \in retired \/ phase[i] \in {"waiting","queued"}
Shutdown == live \/ (\A i \in 1..2: phase[i] \in {"delivered","retired"})
NoDuplicate == ~bad /\ (accepted \cap retired = {})
====
