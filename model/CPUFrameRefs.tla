---- MODULE CPUFrameRefs ----
EXTENDS Naturals, FiniteSets
CONSTANT Fault
Masks == 1..3
VARIABLES gen, refs, cache, frozenGen, frozen, displayed, remembered,
          alive, candidate, painted, expected, expectedAcks, acks, steps
vars == <<gen,refs,cache,frozenGen,frozen,displayed,remembered,
          alive,candidate,painted,expected,expectedAcks,acks,steps>>
Init == /\ gen=0 /\ refs={} /\ cache={}
        /\ frozenGen=0 /\ frozen={} /\ displayed={} /\ remembered={}
        /\ alive={} /\ candidate={} /\ painted=FALSE /\ expected={}
        /\ expectedAcks=0 /\ acks=0 /\ steps=0
Prepare == /\ steps<8 /\ gen<3 /\ ~painted
           /\ gen'=gen+1 /\ refs'={}
           /\ frozenGen'=IF Fault=1 THEN frozenGen ELSE 0
           /\ frozen'=IF Fault=1 THEN frozen ELSE {}
           /\ steps'=steps+1
           /\ UNCHANGED <<cache,displayed,remembered,alive,candidate,painted,expected,expectedAcks,acks>>
Load == /\ steps<8 /\ gen>0 /\ frozenGen=0 /\ ~painted
        /\ \E m \in Masks: /\ cache'=cache\cup{m}
                             /\ refs'=refs\cup{m}
                             /\ alive'=alive\cup{m}
        /\ steps'=steps+1
        /\ UNCHANGED <<gen,frozenGen,frozen,displayed,remembered,candidate,painted,expected,expectedAcks,acks>>
Freeze == /\ steps<8 /\ gen>0 /\ frozenGen=0 /\ ~painted
          /\ frozenGen'=gen /\ frozen'=refs /\ steps'=steps+1
          /\ UNCHANGED <<gen,refs,cache,displayed,remembered,alive,candidate,painted,expected,expectedAcks,acks>>
Evict == /\ steps<8 /\ cache#{}
         /\ cache'={}
         /\ alive'=IF Fault=2 THEN alive\cache
                     ELSE alive\(cache\(refs\cup frozen\cup displayed\cup remembered\cup candidate))
         /\ steps'=steps+1
         /\ UNCHANGED <<gen,refs,frozenGen,frozen,displayed,remembered,candidate,painted,expected,expectedAcks,acks>>
Paint == /\ steps<8 /\ gen>0 /\ ~painted
         /\ candidate'=IF frozenGen>0 THEN frozen ELSE refs
         /\ painted'=TRUE /\ steps'=steps+1
         /\ UNCHANGED <<gen,refs,cache,frozenGen,frozen,displayed,remembered,alive,expected,expectedAcks,acks>>
Present == /\ steps<8 /\ painted
           /\ \E ok \in BOOLEAN:
               /\ displayed'=IF ok \/ Fault=3 THEN candidate ELSE displayed
               /\ remembered'=IF ok \/ Fault=3 THEN refs ELSE remembered
               /\ expected'=IF ok THEN refs ELSE expected
               /\ acks'=IF ok \/ Fault=3 THEN acks+1 ELSE acks
               /\ expectedAcks'=IF ok THEN expectedAcks+1 ELSE expectedAcks
           /\ painted'=FALSE /\ candidate'={} /\ steps'=steps+1
           /\ UNCHANGED <<gen,refs,cache,frozenGen,frozen,alive>>
Next == Prepare \/ Load \/ Freeze \/ Evict \/ Paint \/ Present \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ refs\cup frozen\cup displayed\cup remembered\cup candidate\subseteq alive
           /\ (frozenGen=0 \/ frozenGen=gen)
           /\ displayed=expected /\ remembered=expected /\ acks=expectedAcks
====
