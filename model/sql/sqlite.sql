-- 表结构由 GORM 模型 app/ieccaller/internal/model/gormmodel.GormDevicePointMapping 统一管理（AutoMigrate），本文件只提供示例数据。

-- 插入设备映射数据，coa都是1，ioa是1-10
INSERT INTO iec_device_point_mapping (id, station, link_id, host, port, point_id, coa, ioa, device_id, device_name, enable_push, ext_1, ext_2, description)
VALUES ('sample-330kv-1-1', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141z5', 1, 1, 'device_1_1', '遥信设备1-1', 1, 'normal', 'switch', '示例遥信设备1'),
       ('sample-330kv-1-2', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141z6', 1, 2, 'device_1_2', '遥信设备1-2', 1, 'normal', 'switch', '示例遥信设备2'),
       ('sample-330kv-1-3', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141z7', 1, 3, 'device_1_3', '遥信设备1-3', 1, 'alarm', 'temp', '示例遥信设备3'),
       ('sample-330kv-1-4', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141z8', 1, 4, 'device_1_4', '遥信设备1-4', 1, 'alarm', 'pressure', '示例遥信设备4'),
       ('sample-330kv-1-5', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141z9', 1, 5, 'device_1_5', '遥信设备1-5', 1, 'control', 'valve', '示例遥信设备5'),

       ('sample-330kv-1-6', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141za', 1, 6, 'device_1_1', '遥测设备1-6', 1, 'normal', 'voltage', '示例遥测设备6'),
       ('sample-330kv-1-7', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141zb', 1, 7, 'device_1_2', '遥测设备1-7', 1, 'normal', 'current', '示例遥测设备7'),
       ('sample-330kv-1-8', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141zc', 1, 8, 'device_1_3', '遥测设备1-8', 1, 'alarm', 'frequency', '示例遥测设备8'),
       ('sample-330kv-1-9', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141zd', 1, 9, 'device_1_4', '遥测设备1-9', 1, 'control', 'pump', '示例遥测设备9'),
       ('sample-330kv-1-10', '330KV', 'h7gzcl69m2xgqadtno', '10.0.0.1', 2404, 'h7gzcl69m2xgqadtno_1z141ze', 1, 10, 'device_1_5', '遥测设备1-10', 1, 'normal', 'power', '示例遥测设备10');
