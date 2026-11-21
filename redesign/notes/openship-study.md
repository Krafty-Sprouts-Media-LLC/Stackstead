# Openship, studied properly (2026-11-21)

Read from its source, `.references/openship-main/apps/dashboard/src`, for the redesign's "Add an app" journey. Before version 4 only one screenshot had been looked at; the owner asked whether Openship had been studied, and it had not. Paths below are inside that folder.

## What its deploy screen really is

One page, two columns (`app/(dashboard)/(deployment)/deploy/[slug]/page.tsx`). Not a wizard.

**Left, top to bottom, each a quiet section:**
1. **Where it goes**, as one summary line with **Edit** (`components/DeployTargetStep.tsx`, `DeployTargetSummary`). Choosing a server is a step you only open if the summary is wrong. It offers "Save as my default for every deployment".
2. **What it is.** The repository is scanned first (a skeleton shows while it does). When the framework is detected, the whole grid of framework tiles is **replaced by one row**: the logo, the name, a "Detected" badge, and "{framework} defaults applied". The grid appears only if you choose to change it, with "Use detected" to go back (`components/import-project/ProjectSettings.tsx`).
3. **Build settings**, collapsed, already filled (install, build, start commands, output folder, port). Build and Start are each a switch.
4. **A Dockerfile changes the page:** "Dockerfile Detected. No build settings needed - your Dockerfile defines the build process. Just configure the port" (`DockerSettings.tsx`). A sub-folder is a "Source Folder" field.
5. **A Compose file changes the page again** (`ComposeServices.tsx`): every service is listed; each is "Private by default / Internal service" with a switch to give it a "Public domain" and a pick of its port; "Root .env found: import 12 variables"; shared variables apply to every service.
6. **Environment variables**, collapsible: paste a whole `.env` anywhere; each variable is marked "Loaded from .env", "Needs value" or "Fallback default"; setting `PORT` says "Runtime port set to 3000 from PORT" (`EnvironmentVariables.tsx`).
7. **Health checks**, collapsed and **off**, and the collapsed line says what off means: "Off: the deploy finishes as soon as your app is running" (`project-settings/ReadinessSection.tsx`).
8. The project's name, taken from the repository.

**Right, staying in view while you scroll** (`components/Sidebar.tsx`, `BuildSummary.tsx`):
- the repository and a branch picker with search;
- **Domain**: Free subdomain ("ready instantly"), Custom domain, or None ("internal only");
- **Deploy**, the one main button;
- **Deploy Summary**: domain, framework, where it builds, port, server. For Compose, a **Deploy Checklist**: services detected, "2 of 5 exposed", variables set;
- a guard before a pointless deploy: "No public service is reachable. Before deploying: pick the service that should be public; enable exposure for it."

**A custom domain** opens "Point your domain, then deploy": the exact DNS records with a Copy on each, what each record is for in a sentence, "or skip and add DNS later" (`DnsConfiguration.tsx`).

**After Deploy:** a stepper ("3 / 6" with the step's name) over a terminal, ending "Deployment Successful" and "Services are healthy" (`components/import-project/DeploymentStepper.tsx`, `DeploymentProcessing.tsx`).

## Adding a server (`servers/new/`)

A form: name (optional), IP, port, user, and authentication as a pick of Password, SSH Key or Agent; "Test Connection" turns into "Connected"; then "Save & Continue to Setup", which checks the server and installs components in rows with their state. Stackstead's one command is simpler than this and stays.

## Its Home

A greeting, "Your projects" as a grid of cards, a tip card, an activity card, an apps card (`DashboardHomeClient.tsx`). Projects in cards: close to what version 4 drew and the owner rejected. What the owner likes in Openship is its flows, not its Home.

## What makes it feel good (the principles, not the pixels)

1. **Scan first, then show the answer.** The person confirms what was found; they are not asked what they have.
2. **A decided thing is one line.** Detected framework, chosen server, defaults applied: each a line with a way to change it. The full choice is hidden until wanted.
3. **The page reshapes to what you have.** App, Dockerfile, Compose and monorepo get different sections; you never see fields for another kind.
4. **Off by default, and the off state explains itself** in a sentence, so nobody opens a section to learn what they are missing.
5. **One Deploy, always in view,** beside a summary of exactly what will happen.
6. **It stops you before a mistake** (nothing reachable) with the two steps to fix it.
7. **Pasting beats typing:** a whole `.env`, DNS records with Copy.

## Where Stackstead should do better

- Openship asks you to pick which Compose service is public. Stackstead can pick it (the one with a web port and no database image) and say so.
- Openship has no notion of fit. Stackstead knows each server's memory and can choose the server, and say when an app will not fit one.
- A database in a Compose file is just another service to Openship. Stackstead has managed databases with backups: offer to run PostgreSQL and Redis as Stackstead databases, backed up from the first night.
- A sidecar nginx in front of an app is not needed behind Stackstead's own proxy: say so and leave it out, with a way to keep it.
- Openship's page is still long. With everything detected, Stackstead's can be shorter: the parts, where, address, Deploy.
