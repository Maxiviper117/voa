---- MODULE WaylandGPU ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
VARIABLES policy, backend, host, serial, acked, prepared, lostHost, recovered, badPresent, suspended
vars == <<policy,backend,host,serial,acked,prepared,lostHost,recovered,badPresent,suspended>>
Init == /\ policy \in {"auto","gpu","cpu"} /\ backend="probe" /\ host=1
        /\ serial=0 /\ acked=0 /\ prepared=0 /\ lostHost=0 /\ recovered=FALSE /\ badPresent=FALSE /\ suspended=FALSE
Configure == /\ serial<2 /\ serial'=serial+1
             /\ UNCHANGED <<policy,backend,host,acked,prepared,lostHost,recovered,badPresent,suspended>>
Ack == /\ serial>acked /\ acked'=serial
       /\ UNCHANGED <<policy,backend,host,serial,prepared,lostHost,recovered,badPresent,suspended>>
ProbeOK == /\ backend="probe" /\ policy#"cpu" /\ backend'="gpu"
           /\ UNCHANGED <<policy,host,serial,acked,prepared,lostHost,recovered,badPresent,suspended>>
ProbeFail == /\ backend="probe"
             /\ IF policy="gpu" /\ Mode#1 THEN /\ backend'="failed" /\ host'=host
                 ELSE /\ backend'="cpu" /\ host'=(IF policy="cpu" THEN host ELSE host+1)
             /\ UNCHANGED <<policy,serial,acked,prepared,lostHost,recovered,badPresent,suspended>>
Loss == /\ backend="gpu"
        /\ lostHost'=host
        /\ IF policy="gpu" /\ Mode#1 THEN /\ backend'="failed" /\ host'=host /\ recovered'=FALSE
            ELSE /\ backend'="cpu" /\ host'=(IF Mode=2 THEN host+1 ELSE host) /\ recovered'=TRUE
        /\ prepared'=0 /\ UNCHANGED <<policy,serial,acked,badPresent,suspended>>
Prepare == /\ backend \in {"gpu","cpu"} /\ serial>0 /\ ~suspended /\ (acked=serial \/ Mode=4)
           /\ prepared'=serial
           /\ UNCHANGED <<policy,backend,host,serial,acked,lostHost,recovered,badPresent,suspended>>
Present == /\ backend \in {"gpu","cpu"} /\ prepared>0 /\ ~suspended
           /\ (prepared=serial \/ Mode=3)
           /\ badPresent'=(prepared#serial \/ acked#serial)
           /\ UNCHANGED <<policy,backend,host,serial,acked,prepared,lostHost,recovered,suspended>>
Suspend == /\ suspended'=~suspended /\ prepared'=0
           /\ UNCHANGED <<policy,backend,host,serial,acked,lostHost,recovered,badPresent>>
Next == Configure \/ Ack \/ ProbeOK \/ ProbeFail \/ Loss \/ Prepare \/ Present \/ Suspend
Spec == Init /\ [][Next]_vars
Correct == /\ (policy="gpu" => backend#"cpu")
           /\ (recovered => host=lostHost)
           /\ ~badPresent
====
