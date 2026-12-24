---- MODULE DisplayScale ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES scale, pixels, actor, dirty, prepared, glyphScale, shown, inputBad, phase, observed
vars == <<scale,pixels,actor,dirty,prepared,glyphScale,shown,inputBad,phase,observed>>
Init == /\ scale = 1 /\ pixels = 4 /\ actor = 1 /\ dirty = FALSE /\ phase = "idle"
        /\ prepared = <<1,4,1>> /\ glyphScale = 1 /\ shown = prepared
        /\ inputBad = FALSE /\ observed = 4
Move(s,p) == /\ s \in 1..2 /\ p \in {4,8} /\ <<s,p>> # <<scale,pixels>>
             /\ scale' = s /\ pixels' = p
             /\ dirty' = (dirty \/ p # pixels \/ (s # scale /\ Mode # 1))
             /\ UNCHANGED <<actor,prepared,glyphScale,shown,inputBad,phase,observed>>
Commit == /\ actor < 3 /\ actor' = actor+1
          /\ UNCHANGED <<scale,pixels,dirty,prepared,glyphScale,shown,inputBad,phase,observed>>
Begin == /\ phase = "idle" /\ (dirty \/ actor > shown[3])
         /\ prepared' = <<scale,IF Mode = 3 THEN 4 ELSE pixels,actor>>
         /\ glyphScale' = IF Mode = 2 THEN shown[1] ELSE scale
         /\ observed' = pixels /\ phase' = "render"
         /\ UNCHANGED <<scale,pixels,actor,dirty,shown,inputBad>>
Present == /\ phase = "render" /\ phase' = "idle" /\ shown' = prepared
           /\ dirty' = (prepared[1] # scale \/ prepared[2] # pixels)
           /\ UNCHANGED <<scale,pixels,actor,prepared,glyphScale,inputBad,observed>>
Input == /\ phase = "idle" /\ (~dirty \/ Mode = 4)
         /\ inputBad' = (shown[1] # scale \/ shown[2] # pixels)
         /\ UNCHANGED <<scale,pixels,actor,dirty,prepared,glyphScale,shown,phase,observed>>
Next == (\E s \in 1..2,p \in {4,8}:Move(s,p)) \/ Commit \/ Begin \/ Present \/ Input
Spec == Init /\ [][Next]_vars
Safe == /\ (phase = "idle" /\ ~dirty => shown[1] = scale /\ shown[2] = pixels)
        /\ (phase = "render" => glyphScale = prepared[1] /\ prepared[2] = observed)
        /\ ~inputBad
====
