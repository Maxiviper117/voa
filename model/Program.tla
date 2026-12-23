---- MODULE Program ----
EXTENDS Naturals
CONSTANT Bug
VARIABLES lane, turn, owner, phase, launched, pulse
vars == <<lane,turn,owner,phase,launched,pulse>>

Init == /\ lane = "worker" /\ turn = "input" /\ owner = TRUE
        /\ phase = "saving" /\ launched = FALSE /\ pulse = FALSE

Finish == /\ lane = "worker" /\ lane' = "full"
          /\ UNCHANGED <<turn,owner,phase,launched,pulse>>

Input == /\ (turn = "input" \/ lane # "full" \/ Bug = 1)
         /\ pulse' = ~pulse /\ turn' = "done"
         /\ UNCHANGED <<lane,owner,phase,launched>>

Accept == /\ turn = "done" /\ lane = "full"
          /\ lane' = "taken" /\ turn' = "input"
          /\ launched' = (Bug = 2)
          /\ UNCHANGED <<phase,owner,pulse>>

Commit == /\ lane = "taken"
          /\ lane' = "empty"
          /\ phase' \in {"saved","unknown","retired"}
          /\ owner' = (phase' # "retired")
          /\ launched' = (owner' \/ Bug = 3)
          /\ UNCHANGED <<turn,pulse>>

Dispatch == Input \/ Accept \/ Commit
Spec == Init /\ [][Finish \/ Dispatch]_vars
             /\ WF_vars(Finish) /\ WF_vars(Dispatch) /\ WF_vars(Commit)
Safe == launched => (owner /\ phase \in {"saved","unknown"})
Progress == <>(phase # "saving")
====
