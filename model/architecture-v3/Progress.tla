---- MODULE Progress ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES input, completion, phase, turn, live
vars == <<input,completion,phase,turn,live>>
Init ==
 /\ input = FALSE
 /\ completion = 0
 /\ phase = <<"waiting","waiting">>
 /\ turn = "input"
 /\ live = TRUE
FillInput ==
 /\ live /\ ~input
 /\ input' = TRUE
 /\ UNCHANGED <<completion,phase,turn,live>>
Admit(i) ==
 /\ live /\ phase[i] = "waiting" /\ completion = 0
 /\ completion' = i
 /\ phase' = [phase EXCEPT ![i] = "queued"]
 /\ UNCHANGED <<input,turn,live>>
Admission == \E i \in 1..2: Admit(i)
TakeCompletion ==
 /\ live /\ completion # 0
 /\ (~input \/ (turn = "completion" /\ Mode # 1))
 /\ phase' = [phase EXCEPT ![completion] = "done"]
 /\ completion' = 0
 /\ turn' = "input"
 /\ UNCHANGED <<input,live>>
TakeInput ==
 /\ live /\ input
 /\ (completion = 0 \/ turn = "input" \/ Mode = 1)
 /\ input' = FALSE
 /\ turn' = "completion"
 /\ UNCHANGED <<completion,phase,live>>
Dispatch == TakeInput \/ TakeCompletion
Shutdown ==
 /\ live
 /\ live' = FALSE
 /\ input' = FALSE
 /\ completion' = 0
 /\ phase' = <<IF phase[1]="done" THEN "done" ELSE "retired",IF phase[2]="done" THEN "done" ELSE "retired">>
 /\ UNCHANGED turn
Next == FillInput \/ Admission \/ Dispatch \/ Shutdown
Spec == Init /\ [][Next]_vars /\ WF_vars(Dispatch) /\ WF_vars(Admission)
UnfairSpec == Init /\ [][Next]_vars
Settled(i) == phase[i] \in {"done","retired"}
CompletionProgress == \A i \in 1..2: (phase[i] \in {"waiting","queued"}) ~> Settled(i)
Quiescent == ~live \/ (~input /\ Settled(1) /\ Settled(2))
NoStuckDuringWork == ENABLED (Admission \/ Dispatch) \/ Quiescent
InputProgress == input ~> ~input
SlotCoherent == IF completion = 0 THEN \A i \in 1..2: phase[i] # "queued" ELSE (phase[completion] = "queued" /\ phase[3-completion] # "queued")
====
