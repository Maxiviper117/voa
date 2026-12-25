---- MODULE NativeDrop ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES generation, source, active, dropped, target, reads, admitted, count, bad
vars == <<generation,source,active,dropped,target,reads,admitted,count,bad>>
Init == /\ generation=1 /\ source=0 /\ active=FALSE /\ dropped=FALSE
        /\ target=0 /\ reads=0 /\ admitted=0 /\ count=0 /\ bad=FALSE
Running == count<6
Enter(s) == /\ Running /\ s\in{1,2}
            /\ source'=s /\ active'=TRUE /\ dropped'=FALSE /\ target'=generation
            /\ reads'=(IF Mode=1 THEN reads+1 ELSE reads)
            /\ bad'=(bad \/ Mode=1)
            /\ count'=count+1 /\ UNCHANGED <<generation,admitted>>
Leave == /\ Running /\ active /\ active'=FALSE /\ dropped'=FALSE /\ count'=count+1
         /\ UNCHANGED <<generation,source,target,reads,admitted,bad>>
Replace == /\ Running /\ generation'=generation+1 /\ count'=count+1
           /\ UNCHANGED <<source,active,dropped,target,reads,admitted,bad>>
Drop(s) == /\ Running /\ active /\ ~dropped /\ (source=s \/ Mode=2)
           /\ (target=generation \/ Mode=3)
           /\ reads'=reads+1 /\ dropped'=TRUE /\ count'=count+1
           /\ bad'=(bad \/ s#source \/ target#generation)
           /\ UNCHANGED <<generation,source,active,target,admitted>>
Complete == /\ Running /\ active /\ dropped /\ (target=generation \/ Mode=3)
            /\ admitted'=admitted+1 /\ active'=(IF Mode=4 THEN active ELSE FALSE)
            /\ bad'=(bad \/ target#generation \/ admitted+1>reads)
            /\ count'=count+1 /\ UNCHANGED <<generation,source,dropped,target,reads>>
Next == (\E s\in{1,2}:Enter(s) \/ Drop(s)) \/ Leave \/ Replace \/ Complete \/ (~Running /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~bad /\ admitted<=reads
====
