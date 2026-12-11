from rest_framework import serializers
from .models import Order


class OrderCreateSerializer(serializers.Serializer):
    customer_id = serializers.IntegerField()
    notes = serializers.CharField(required=False, allow_null=True)
    status = serializers.CharField(required=False)


class OrderSerializer(serializers.ModelSerializer):
    notes = serializers.CharField(required=False, allow_null=True)

    class Meta:
        model = Order
        fields = ['customer_id', 'status', 'notes']
