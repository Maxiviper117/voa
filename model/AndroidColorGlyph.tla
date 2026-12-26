---- MODULE AndroidColorGlyph ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES face, tint, cache, retained, fresh, read, output
vars == <<face,tint,cache,retained,fresh,read,output>>
Key(f,t) == <<f, IF f=1 THEN 0 ELSE t>>
Pixel(f,t) == IF f=1 THEN 7 ELSE 10+t
Init == /\ face=1 /\ tint=1 /\ cache={} /\ retained=0 /\ fresh=0 /\ read=FALSE /\ output=0
Select == /\ face' \in {1,2} /\ tint' \in {1,2}
          /\ read'=FALSE /\ output'=0 /\ UNCHANGED <<cache,retained,fresh>>
Raster == /\ ~read
          /\ LET key == IF Mode=1 THEN <<face,0>> ELSE Key(face,tint)
                 hits == {v \in cache: v[1]=key}
             IN /\ output'=IF hits={} THEN Pixel(face,tint) ELSE (CHOOSE v \in hits: TRUE)[2]
                /\ cache'=IF hits={} THEN cache \cup {<<key,Pixel(face,tint)>>} ELSE cache
          /\ read'=TRUE
          /\ UNCHANGED <<face,tint,retained,fresh>>
Retain == /\ read /\ retained'=output
          /\ fresh'=output /\ UNCHANGED <<face,tint,cache,read,output>>
Evict == /\ cache'={} /\ retained'=IF Mode=2 THEN 0 ELSE retained
         /\ UNCHANGED <<face,tint,fresh,read,output>>
Next == Select \/ Raster \/ Retain \/ Evict
Spec == Init /\ [][Next]_vars
Correctness == /\ (read => output=Pixel(face,tint)) /\ retained=fresh
====
