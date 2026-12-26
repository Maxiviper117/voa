---- MODULE PortableIcons ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Keys == 1..4
VARIABLES cache, identities, refs, failed, glyphs, steps
vars == <<cache,identities,refs,failed,glyphs,steps>>
Init == /\ cache={} /\ identities={} /\ refs={} /\ failed=FALSE /\ glyphs={}
        /\ steps=0
Acquire == /\ steps<6
           /\ \E key \in Keys:
                LET hits == {p \in cache: p[1]=key \/ (Mode=1 /\ p[1]#key)}
                    fresh == << key,steps+1 >>
                    entry == IF hits={} THEN fresh ELSE CHOOSE p \in hits: TRUE
                IN /\ cache'=IF hits={} THEN (IF Cardinality(cache)>=2 THEN {fresh} ELSE cache \cup {fresh}) ELSE cache
                   /\ identities'=IF hits={} THEN identities \cup {fresh} ELSE identities
                   /\ refs'=refs \cup {<< key,entry[2] >>}
                   /\ glyphs'=IF Mode=4 THEN glyphs \cup {entry[2]} ELSE glyphs
                   /\ steps'=steps+1 /\ UNCHANGED failed
Evict == /\ steps<6 /\ cache#{}
         /\ cache'={}
         /\ identities'=IF Mode=2 THEN identities\cache ELSE identities
         /\ steps'=steps+1 /\ UNCHANGED <<refs,failed,glyphs>>
Reject == /\ steps<6
          /\ failed'=TRUE
          /\ refs'=IF Mode=3 THEN refs \cup {<< 0,0 >>} ELSE refs
          /\ steps'=steps+1 /\ UNCHANGED <<cache,identities,glyphs>>
Next == Acquire \/ Evict \/ Reject \/ (steps=6 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ Cardinality(cache)<=2
           /\ cache \subseteq identities
           /\ refs \subseteq identities
           /\ \A p \in identities: p[1] \in Keys
           /\ glyphs={}
====
