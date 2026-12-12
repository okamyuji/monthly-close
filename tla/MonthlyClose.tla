---- MODULE MonthlyClose ----
EXTENDS Naturals, FiniteSets
CONSTANTS N, Dedup, Keep, Late
VARIABLES raw, loads, cut, shown
vars == <<raw, loads, cut, shown>>
Events == 1..N
Arrived == {r[1] : r \in raw}
Init == raw = {} /\ loads = 0 /\ cut = 0 /\ shown = 0
\* 1回の取り込みで、新しいイベントか再送のどちらも届き得る
Load == /\ loads < N + 1
        /\ \E S \in (SUBSET Events) \ {{}} : raw' = raw \cup {<<e, loads + 1>> : e \in S}
        /\ loads' = loads + 1 /\ UNCHANGED <<cut, shown>>
Canonical(r) == \A q \in raw : q[1] = r[1] => IF Keep = "first" THEN q[2] >= r[2] ELSE q[2] <= r[2]
Total(c) == Cardinality({r \in raw : r[2] <= c /\ (Dedup => Canonical(r))})
Close == /\ cut = 0 /\ loads > 0 /\ cut' = loads /\ shown' = Total(loads) /\ UNCHANGED <<raw, loads>>
Next == Load \/ Close
Spec == Init /\ [][Next]_vars
Current == IF cut > 0 /\ Late = "drop" THEN Total(cut) ELSE Total(loads)
NoDouble == Total(loads) <= Cardinality(Arrived)
ClosedStable == cut > 0 => shown = Total(cut)
NothingVanishes == Current >= Cardinality(Arrived)
====
