---- MODULE WaylandBuffers ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Slots == 1..2
Pixels == 1..2
VARIABLES source, serial, acked, size, extent, content, held, frozen, generation, latest, committed, published, valid, closed
vars == <<source,serial,acked,size,extent,content,held,frozen,generation,latest,committed,published,valid,closed>>
Init == /\ source=[p \in Pixels |-> 0] /\ serial=0 /\ acked=0 /\ size=1
        /\ extent=[s \in Slots |-> 0] /\ content=[s \in Slots |-> source]
        /\ held={} /\ frozen=content /\ generation=[s \in Slots |-> 0] /\ latest=0 /\ committed=0
        /\ published=source /\ valid=FALSE /\ closed=FALSE
Edit == /\ ~closed /\ \E p \in Pixels: source'=[source EXCEPT ![p]=1-@]
        /\ UNCHANGED <<serial,acked,size,extent,content,held,frozen,generation,latest,committed,published,valid,closed>>
Configure == /\ ~closed /\ serial<2 /\ serial'=serial+1 /\ size'=3-size
             /\ valid'=FALSE
             /\ UNCHANGED <<source,acked,extent,content,held,frozen,generation,latest,committed,published,closed>>
Ack == /\ ~closed /\ serial>acked /\ acked'=serial
       /\ UNCHANGED <<source,serial,size,extent,content,held,frozen,generation,latest,committed,published,valid,closed>>
Submit == /\ ~closed /\ ((acked=serial /\ serial>0) \/ Mode=1)
          /\ \E s \in Slots:
             /\ (s\notin held \/ Mode=2)
             /\ content'=[content EXCEPT ![s]=source]
             /\ frozen'=(IF s\in held THEN frozen ELSE [frozen EXCEPT ![s]=source])
             /\ generation'=[generation EXCEPT ![s]=serial]
             /\ extent'=[extent EXCEPT ![s]=size]
             /\ held'=held\cup{s}
             /\ latest'=s /\ committed'=serial /\ valid'=TRUE /\ published'=source
          /\ UNCHANGED <<source,serial,acked,size,closed>>
Defer == /\ ~closed /\ held=Slots /\ (source#published \/ ~valid)
         /\ valid'=FALSE /\ published'=(IF Mode=3 THEN source ELSE published)
         /\ UNCHANGED <<source,serial,acked,size,extent,content,held,frozen,generation,latest,committed,closed>>
Release == /\ ~closed /\ \E s \in held: held'=held\{s}
           /\ UNCHANGED <<source,serial,acked,size,extent,content,frozen,generation,latest,committed,published,valid,closed>>
Close == /\ ~closed /\ closed'=TRUE /\ valid'=FALSE /\ held'={}
         /\ UNCHANGED <<source,serial,acked,size,extent,content,frozen,generation,latest,committed,published>>
Next == Edit \/ Configure \/ Ack \/ Submit \/ Defer \/ Release \/ Close \/ (closed /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ \A s \in held: content[s]=frozen[s]
           /\ (latest\in Slots => published=content[latest])
           /\ (valid => /\ latest\in Slots /\ committed=serial /\ acked=serial /\ serial>0
                        /\ extent[latest]=size /\ generation[latest]=serial)
           /\ (closed => held={})
====
