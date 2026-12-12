from rest_framework import serializers


class OrderCreateSerializer(serializers.Serializer):
    client_id = serializers.IntegerField(required=True)
    total = serializers.DecimalField(required=True, max_digits=10, decimal_places=2)
