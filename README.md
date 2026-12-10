# crux

[![Build](https://github.com/cruciblehq/crux/actions/workflows/build.yml/badge.svg)](https://github.com/cruciblehq/crux/actions/workflows/build.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://cruciblehq.github.io/crux/badges/coverage.json)](https://cruciblehq.github.io/crux/coverage/coverage.html)

Crux is a command-line tool for scaffolding, building, packaging, distributing,
and deploying Crucible resources.

## Layout

- `crux`: The command-line tool.
- `cruxd`: The agent that runs on each instance.
- `spec`: What Crucible programs must agree on: protocols, contracts, and formats.
- `utils`: Generic Go packages.

# A Heartfelt Welcoming

If you're here, you've probably been invited to our **Alpha Developer Program**.
We welcome thee! You're helping shape the foundations of Crucible.

## The Crucible Concept

Crucible reimagines how software is built by separating app development into
two layers:

* Developers contribute the **operational logic** that makes systems function.
These contributions - called _resources_ - define services and how frontends
interact with them. This is the engine that powers Crucible's ecosystem.

* Product professionals handle the **composition stage**. They choose which
backend services to integrate. Each service includes a set of frontend widgets
that become available once the product professional selects that service. They
can then drag and drop these widgets onto a canvas to compose user experiences -
the logic is already built-in.

When a product professional pays to use a service, **Crucible shares part of
that revenue** with the developer whose logic enables it. Developers build.
Product professionals compose. Both benefit.

## The Tiered Model

Crucible features a **tiered model** to reward developer participation. As
developers contribute, they earn **points** that raise their tier and unlock
new rewards.

Each tier increases their **revenue share**, up to **75%** at the highest tier.
The more a developer contributes to Crucible's ecosystem, the more they earn
from the services that depend on their work.

# The Alpha Developer Program

Our **Alpha Developer Program** was designed to test Crucible's early developer
experience. We're focusing on feedback - not full functionality - to refine
Crucible's foundations.

## What We Expect From You

1. **Scaffold** a service using `crux`
2. **Explore and modify** the generated code
3. **Test, build, and package** the service
4. **Submit it to Crucible Hub** with the required metadata
5. **Answer a few questions** about your experience (see below)
6. **Report issues** on GitHub

## What We Offer in Return

First and foremost, you'll get all the benefits of a typical Crucible contributor:

- **5 points for each linked account** (GitHub and Stack Overflow)
- **20 points for contributing your first Crucible resource**
- **Progression of up to two tiers**, granting a lifetime 5% revenue share increase
- A **verified contributor status** badge
- An **OG badge**, granted only to the first 1.000 active users
- **Your own hub** of Crucible resources
- **Access to analytics** on resource usage and revenue performance

Additionally, developers who complete this program will also receive:

- A **permanent 2% revenue share** increase
- An **additional 3% revenue share** increase while active in Developer Programs
- An **exclusive recognition badge** for the Alpha Developer Program
- **Early access** to upcoming Crucible features
- **Access to exclusive contributor channels** and roadmap discussions
- **Priority eligibility for future bounties and grants**
- **$100 USD in platform credit** (to be disbursed at a later date to be announced)

These bonuses stack with the tiered model, allowing participants the **unique
opportunity** to reach up to **80% total revenue share**.

The program benefits will be granted as an **exclusive NFT** created for this
purpose. The holder of the NFT will be entitled to any uncollected benefits.

Your participation helps shape Crucible's early experience - and you'll share
in the success that follows.

## How to Participate

Participating is easy, requiring only a few steps.

### 1. Install `crux`

TBD

### 2. Scaffold a Service

A **service** is a Crucible resource that runs on the backend. It processes
requests and exposes functionality to other resources through APIs.

To scaffold a service, open a terminal and type:

```sh
crux init
```

This creates a simple service on the working directory. See other scaffolding
options with `crux init --help`.

Once the service is created, refer to the included `README` file for additional
instructions. It explains how to test, build, package, and distribute your service.

### 3. Create an Account on Crucible Hub

Crucible Hub is a repository of Crucible resources. Go to (TBD) and register an
account. We'll need to approve your account, so please be patient and register
in advance.

### 4. Answer a Few Questions

To commit your participation in this program, send us an email to (TBD)
answering the following questions:

1. What wasn't clear about the onboarding experience?
2. What wasn't clear about service structure and functionality?
3. What do you think would be the most important feature additions to make
services more expressive?
4. Did the Crux CLI behave as expected during every stage?
5. Did the tooling feedback and error messages provide enough guidance?
6. Was filling in the service metadata boring or error prone? How would you
change this experience?
7. What aspects of the developer experience felt confusing, slow, or broken?

We expect honest feedback - please send us a bit of tough love!

# Reporting Issues

Please report bugs and other issues on [Crucible HQ](https://github.com/cruciblehq).

# Finding Help and Other Channels

Reach out to us at:

- Email TBD
- Discord channel

# License

All rights reserved.
