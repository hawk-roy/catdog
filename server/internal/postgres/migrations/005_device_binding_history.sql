CREATE INDEX pet_device_bindings_latest ON pet_device_bindings (
    device_id, valid_to DESC, valid_from DESC, binding_id DESC
);
