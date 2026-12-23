---- MODULE Projection ----
EXTENDS Naturals
CONSTANT Bug
VARIABLES model, label, action, focus, displayed, prior
vars == <<model,label,action,focus,displayed,prior>>
Init == /\ model=0 /\ label=0 /\ action=0 /\ focus=0
        /\ displayed=0 /\ prior=0
Commit == /\ model < 3 /\ model'=model+1
          /\ label'=model'
          /\ action'=IF Bug=1 THEN action ELSE model' \div 2
          /\ focus'=IF Bug=2 THEN focus ELSE model' \div 2
          /\ UNCHANGED <<displayed,prior>>
Present == /\ displayed < model
           /\ prior'=displayed /\ displayed'=model
           /\ UNCHANGED <<model,label,action,focus>>
Late == /\ Bug=3 /\ displayed>0
        /\ prior'=displayed /\ displayed'=displayed-1
        /\ UNCHANGED <<model,label,action,focus>>
Next == Commit \/ Present \/ Late \/ (model=3 /\ displayed=3 /\ UNCHANGED vars)
Safe == /\ label=model /\ focus=model \div 2 /\ action=focus
        /\ prior<=displayed /\ displayed<=model
====
