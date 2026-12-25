---- MODULE NativeVulkanRetained ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Slots == {1,2}
Pixels == {1,2,3}
VARIABLES rev, versions, slotRev, slotPixels, geometry, slotGeometry, pinned, broken, steps
vars == <<rev,versions,slotRev,slotPixels,geometry,slotGeometry,pinned,broken,steps>>
Init == /\ rev=0 /\ versions=[p\in Pixels|->0]
        /\ slotRev=[s\in Slots|->0]
        /\ slotPixels=[s\in Slots|->[p\in Pixels|->0]]
        /\ geometry=1 /\ slotGeometry=[s\in Slots|->0]
        /\ pinned={} /\ broken=FALSE /\ steps=0
Edit(p) == /\ steps<8 /\ rev'=rev+1
           /\ versions'=[versions EXCEPT ![p]=rev+1]
           /\ steps'=steps+1
           /\ UNCHANGED <<slotRev,slotPixels,geometry,slotGeometry,pinned,broken>>
Layout == /\ steps<8 /\ geometry'=geometry+1 /\ steps'=steps+1
          /\ UNCHANGED <<rev,versions,slotRev,slotPixels,slotGeometry,pinned,broken>>
Submit(s) == /\ steps<8 /\ (s\notin pinned \/ Mode=3)
             /\ LET next == [p\in Pixels|->IF versions[p]>slotRev[s] /\ (Mode#1 \/ versions[p]=rev) THEN versions[p] ELSE slotPixels[s][p]]
                    g == IF Mode=4 /\ slotGeometry[s]#0 THEN slotGeometry[s] ELSE geometry
                IN /\ slotPixels'=[slotPixels EXCEPT ![s]=next]
                   /\ slotRev'=[slotRev EXCEPT ![s]=rev]
                   /\ slotGeometry'=[slotGeometry EXCEPT ![s]=g]
                   /\ broken'=(broken \/ next#versions \/ g#geometry \/ s\in pinned)
             /\ pinned'=pinned\cup{s} /\ steps'=steps+1
             /\ UNCHANGED <<rev,versions,geometry>>
Defer(s) == /\ steps<8 /\ s\notin pinned
            /\ slotRev'=[slotRev EXCEPT ![s]=IF Mode=2 THEN rev ELSE @]
            /\ steps'=steps+1
            /\ UNCHANGED <<rev,versions,slotPixels,geometry,slotGeometry,pinned,broken>>
Release(s) == /\ steps<8 /\ s\in pinned
              /\ pinned'=pinned\{s} /\ steps'=steps+1
              /\ UNCHANGED <<rev,versions,slotRev,slotPixels,geometry,slotGeometry,broken>>
Next == (\E p\in Pixels:Edit(p)) \/ Layout \/ (\E s\in Slots:Submit(s) \/ Defer(s) \/ Release(s)) \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == ~broken /\ \A s\in Slots,p\in Pixels: (versions[p]<=slotRev[s]) => slotPixels[s][p]=versions[p]
====
