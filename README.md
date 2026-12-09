Project Sentinel (WardSentinel)

**An Offline-First Healthcare Monitoring and Clinical Support Platform**

Project Sentinel is a healthcare technology project designed to support hospital staff in monitoring patient observations, reviewing vital-sign information and following up on clinical alerts.

The project aims to make patient monitoring information easier to access and organise, helping healthcare workers identify changes that may require closer attention.

> **Project status:** In development. This repository contains an evolving software project and is not a clinically validated medical system.

## The Problem

In busy hospital wards, healthcare workers need to monitor multiple patients and review changes in their vital signs. Important changes can be difficult to track when observations, patient records and alerts are spread across different workflows.

Project Sentinel explores how a centralised digital platform can support the organisation and review of patient-monitoring information.

## Project Goals

- Provide a central dashboard for patient-monitoring activities.
- Organise patient records and observation information.
- Present vital-sign readings in an accessible interface.
- Support the review and follow-up of clinical alerts.
- Explore offline-first functionality for healthcare environments with unreliable internet access.

## Current Features

The project is under active development. Current interface features include:

- **Overview:** A dashboard for navigating the monitoring system.
- **Patient Records:** A section for viewing patient record information.
- **Monitoring:** An interface for reviewing vital-sign observations.
- **Alerts:** A dedicated area for clinical alert information.
- **Device Readings:** A section for device-related readings.
- **Alert History:** An area for reviewing previous alerts.
- **Interactive Navigation:** JavaScript-powered sidebar navigation and page switching.
- **Patient Selection:** Interactive patient selection within the dashboard.

The monitoring interface includes vital-sign categories such as:

- Respiratory rate
- Oxygen saturation (SpO₂)
- Blood pressure
- Heart rate
- Temperature
- Level of consciousness

## Technology Stack

| Area | Technologies |
|---|---|
| Frontend | HTML5, CSS3, JavaScript |
| Backend | Go (Golang) |
| Database | PostgreSQL |
| API communication | REST APIs, HTTP |

## Project Architecture

Project Sentinel is being developed with a frontend, backend and database structure.

- **Frontend:** Provides the dashboard, navigation and patient-monitoring interfaces.
- **Backend:** Uses Go to support application logic and API communication.
- **Database:** PostgreSQL is being used to structure and manage patient-related application data.

The backend and database components are still being developed and integrated with the frontend.

## Development Roadmap

Planned areas of development include:

- Further frontend and backend integration.
- Expanded patient observation management.
- Clinical alert handling and history.
- NEWS2-based observation scoring.
- Integration with compatible vital-sign monitoring devices and sensors.
- Offline-first data handling and synchronisation.

These are development goals, not claims that the features are already operational.

## Important Clinical Disclaimer

Project Sentinel is a software development project intended to explore healthcare monitoring and clinical support.

It is not a substitute for professional medical judgement, clinical assessment or established hospital procedures. It has not been clinically validated and must not be used to make independent diagnosis or treatment decisions.

Any sample patient information used during development is demonstration data, not real patient information.

## Project Leadership

**Project Lead:** Motunrayo Durojaiye

The project is being developed with clinical input from a registered nurse to help inform its healthcare context and intended use.

## Current Status

Project Sentinel is actively being developed. Features, integrations and documentation may change as development progresses.
