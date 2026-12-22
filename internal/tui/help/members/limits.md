---
title: Limiting a member
order: 6
keywords: [limit, speed, connections, bandwidth, default]
screens: [form/member.limit, form/limit.all]
---
A limit bounds what a member does through the server, on all their machines together. Without one, the relay limits nothing. The list shows the limit that holds for each person, once there is one, such as 2.0 MiB/s, 3×: that speed and three connections at the same time.

- **limit:** what differs for the person of the marked machine.
- **limit for all:** the default for every member without their own.

# The two limits

- **Speed:** how much per second, in both directions. A new speed holds for running connections too.
- **Connections:** how many connections to services at the same time. A smaller number ends none of them, it only turns new ones away.

A connection counts for the person who opens it. Each limit is **a value** you write, **no limit**, or for one member **default**, which follows what holds for all.

# What a limit does not cover

Direct connections between two machines do not run through the server, so no limit holds for them.

"save" sets the limits, "cancel" changes nothing.
