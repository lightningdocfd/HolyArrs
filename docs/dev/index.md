---
title: Develop HolyArrs
description: Build HolyArrs from source, find where code lives, run the checks, call the API and cut a release.
level: Expert
sidebar: { order: 0, label: "Develop" }
---

Build HolyArrs from source, change it in the right place and check the change before you send it.

## Make your first change

Do these in order.

1. [Setup](setup.md): install the tools, build the program and open it on port `6262`.
2. [Contributing](contributing.md): make a change and open a pull request.
3. [Testing](testing.md): run the checks that CI runs.

## Learn the code

- [Architecture](architecture.md): the folder map, the data files and the rules that keep modules apart.
- [Modules](modules.md): what each of the 20 modules owns, the layer order and the structure checks.

## Build on HolyArrs

- [The HolyArrs API](api.md): make a key and call the JSON API, or run your own metadata server.
- [API routes](api-routes.md): every route with the permission it needs.
- [IRC announce](irc-announce.md): how the held-back IRC reader is laid out and tested.

## Maintainers

- [Releasing](releasing.md): release notes, the update list, the image and taking a release back.
- [Plugins](plugins.md): the plugin manifest, the sandbox and how plugins are published.

## Related

- [Reference](../reference/index.md)
- [Get support](../help/get-support.md)
