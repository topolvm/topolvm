## LVMd

LVMd is a gRPC service to manage LVM volumes.  It is composed of two services:
- VGService
    - Provide volume group information: list logical volume, list and watch free bytes
- LVService
    - Provide management of logical volumes: create, remove, resize

## Command-line Flags

| Option      | Type   | Default value            | Description                                |
| ----------- | ------ | ------------------------ | ------------------------------------------ |
| `config`    | string | `/etc/topolvm/lvmd.yaml` | Config file path for device-class settings |
| `container` | -      | not set                  | Set if LVMd runs in the container          |

## Config File Format

```yaml
socket-name: /run/topolvm/lvmd.sock
device-classes:
  - name: ssd
    volume-group: ssd-vg
    spare-gb: 10
    default: true
  - name: hdd
    volume-group: hdd-vg
    spare-gb: 10
  - name: striped
    volume-group: multi-pv-vg
    spare-gb: 10
    stripe: 2
    stripe-size: "64"
  - name: raid
    volume-group: raid-vg
    lvcreate-options:
      - --type=raid1
```

| Name                            | Type                     | Default                  | Description                                                                                                                                                         |
| ------------------------------- | ------------------------ | ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `socket-name`                   | string                   | `/run/topolvm/lvmd.sock` | Unix domain socket endpoint of gRPC                                                                                                                                 |
| `lvm-command-warning-threshold` | duration                 | `5m`                     | How long an LVM command that changes LVM state, such as `lvcreate`, may run before a warning is logged. The warning is repeated at this interval. `0s` disables it. |
| `device-classes`                | `[]DeviceClass`          | -                        | The device-class settings                                                                                                                                           |
| `lvcreate-option-classes`       | `[]LvcreateOptionClass`  | -                        | The lvcreate-option-class settings                                                                                                                                  |

The device-class settings can be specified in the following fields:

| Name               | Type     | Default | Description                                                                        |
| ------------------ | -------- | ------- | ---------------------------------------------------------------------------------- |
| `name`             | string   | -       | The name of a device-class.                                                        |
| `volume-group`     | string   | -       | The group where this device-class creates the logical volumes.                     |
| `spare-gb`         | uint64   | `10`    | Storage capacity in GiB to be spared.                                              |
| `default`          | bool     | `false` | A flag to indicate that this device-class is used by default.                      |
| `stripe`           | uint     | -       | The number of stripes in the logical volume.                                       |
| `stripe-size`      | string   | -       | The amount of data that is written to one device before moving to the next device. |
| `lvcreate-options` | []string | -       | Extra arguments to pass to `lvcreate`, e.g. `["--type=raid1"]`.                    |

> [!NOTE]
> Striping can be configured both using the dedicated options (`stripe` and `stripe-size`) and `lvcreate-options`. Either one can be used but not together since this would lead to duplicate arguments to `lvcreate`. This means that you should never set `lvcreate-options: ["--stripes=n"]` and `stripe: n` at the same time. It is fine to use both as long as `lvcreate-options` are not used for striping:
> ```
> stripe: 2
> lvcreate-options: ["--mirrors=1"]
> ```

The lvcreate-option-class settings can be specified in the following fields.
An lvcreate-option-class is selected with the `topolvm.io/lvcreate-option-class` StorageClass parameter.
When it is selected, `stripe`, `stripe-size`, and `lvcreate-options` of the device-class are not used.

| Name               | Type     | Default | Description                                                                                                                                                                                       |
| ------------------ | -------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`             | string   | -       | The name of an lvcreate-option-class.                                                                                                                                                             |
| `options`          | []string | -       | Extra arguments to pass to `lvcreate`, e.g. `["--type=raid1"]`.                                                                                                                                   |
| `physical-volumes` | []string | -       | **Experimental.** PVs (device paths or `@tag`s) to allocate the logical volumes from. Supported only for thick device-classes. See [below](#restricting-allocation-to-specific-pvs-experimental). |

```yaml
lvcreate-option-classes:
  - name: raid1
    options:
      - --type=raid1
  - name: single-pv
    options:
      - --alloc=cling
    physical-volumes:
      - "@db"
```

### Restricting Allocation to Specific PVs (Experimental)

> [!WARNING]
> This is an experimental feature. Use it at your own risk. It may be changed or removed in the future.

`physical-volumes` restricts the PVs that `lvcreate` allocates the logical volume from.
The values are passed after the VG name, i.e., `lvcreate ... VG [PV ...]`.

- We recommend PV tags (`@tag`) rather than device paths. Device paths may differ between nodes and may change after a reboot.
  You can add a tag to a PV with `pvchange --addtag <tag> <PV>`.
- TopoLVM does not pass the PVs to `lvresize` when expanding a volume. Set `--alloc=cling` in `options` so that LVM saves the allocation policy on the LV and `lvresize` extends the LV only on the PVs it already uses.
- `physical-volumes` cannot be used with thin device-classes. Creating a volume fails with such a combination.

Known limitations:

- Free space is checked, and scheduling is done, for the whole VG. So creating or expanding a volume can fail even when the VG has enough free space. If the scheduler picks a node where the target PVs are full, the PVC may stay pending.
- Volumes of other device-classes or lvcreate-option-classes can also use space on the same PVs, unless you restrict them too.
- On a node without a matching PV, creating a volume always fails.

> [!NOTE]
> After changing the configuration file, you need to restart LVMd to reflect this change. If LVMd is deployed as a DaemonSet, pod restart is needed after changing the corresponding ConfigMap. If you want to restart LVMd automatically after changing configuration, please use 3rd party tools like [Reloader](https://github.com/stakater/Reloader).

## Spare Capacity

LVMd subtracts a certain amount from the free space of a volume group before
reporting the free space of the volume group.

The default spare capacity is 10 GiB.  This can be changed with `--spare` command-line flag.

## API Specification

[See here.](./lvmd-protocol.md)
